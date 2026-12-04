package main

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/locale"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/tailscale/atomicfile"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

var _ DesktopServiceServer = (*desktopService)(nil)

type desktopService struct {
	UnimplementedDesktopServiceServer
	daemon *Daemon
}

func (s *desktopService) GetDaemonInfo(ctx context.Context, empty *emptypb.Empty) (*DaemonInfo, error) {
	identity, err := peerIdentityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	ownership := DaemonOwnership_DAEMON_OWNERSHIP_AVAILABLE
	ownerUserID, err := loadOwner()
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if ownerUserID == identity.UserID {
		ownership = DaemonOwnership_DAEMON_OWNERSHIP_CALLER
	} else if ownerUserID != "" {
		ownership = DaemonOwnership_DAEMON_OWNERSHIP_OTHER
	}
	return &DaemonInfo{
		Version:   C.Version,
		Ownership: ownership,
	}, nil
}

func (s *desktopService) InstallUpdate(ctx context.Context, request *InstallUpdateRequest) (*InstallUpdateResponse, error) {
	identity, err := peerIdentityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	return s.daemon.installUpdate(identity, request.InstallerPath)
}

func (s *desktopService) StartService(ctx context.Context, request *StartServiceRequest) (*emptypb.Empty, error) {
	identity, err := peerIdentityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	s.daemon.lifecycleAccess.Lock()
	defer s.daemon.lifecycleAccess.Unlock()
	if s.daemon.closed {
		return nil, os.ErrClosed
	}
	ownerUserID, err := loadOwner()
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if ownerUserID != "" && ownerUserID != identity.UserID {
		return nil, status.Error(codes.PermissionDenied, "the service is owned by another user")
	}
	err = s.daemon.preparePlatformOwnerLocked(identity)
	if err != nil {
		return nil, err
	}
	err = saveOwner(identity.UserID, identity.SessionID)
	if err != nil {
		return nil, err
	}
	currentOptions, err := loadStartOptions(identity.UserID)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	mergedOptions := currentOptions
	mergedOptions.WasRunning = true
	if request.Options != nil {
		mergedOptions.OOMKillerEnabled = request.Options.OomKillerEnabled
		mergedOptions.OOMKillerDisabled = request.Options.OomKillerDisabled
		mergedOptions.OOMMemoryLimit = request.Options.OomMemoryLimit
		mergedOptions.PowerReportEnabled = request.Options.PowerReportEnabled
	}
	err = s.daemon.startServiceLocked(ctx, identity.UserID, request.ConfigContent, mergedOptions)
	if err != nil {
		return nil, s.daemon.cleanFailedStartLocked(identity.UserID, mergedOptions, err)
	}
	// What is persisted as the boot input is the document that actually started, NOT the request.
	// A start that recovered ran the stored last-good profile; writing the rejected request here
	// made every restart replay that same known failure (config.json is what `restore` reads), even
	// though the transaction's active document never changed.
	effectiveConfig := s.daemon.effectiveServiceConfig(request.ConfigContent)
	directory := userWorkingDirectory(identity.UserID)
	configError := atomicfile.WriteFile(filepath.Join(directory, serviceConfigFileName), []byte(effectiveConfig), 0o600)
	optionsError := saveStartOptions(identity.UserID, mergedOptions)
	if configError != nil || optionsError != nil {
		return nil, s.daemon.cleanFailedStartLocked(identity.UserID, mergedOptions, E.Errors(configError, optionsError))
	}
	return &emptypb.Empty{}, nil
}

func (s *desktopService) ClaimService(ctx context.Context, empty *emptypb.Empty) (*emptypb.Empty, error) {
	identity, err := peerIdentityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	s.daemon.lifecycleAccess.Lock()
	defer s.daemon.lifecycleAccess.Unlock()
	if s.daemon.closed {
		return nil, os.ErrClosed
	}
	ownerUserID, err := loadOwner()
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if ownerUserID == identity.UserID {
		err = s.daemon.preparePlatformOwnerLocked(identity)
		if err != nil {
			return nil, err
		}
		err = saveOwner(identity.UserID, identity.SessionID)
		if err != nil {
			return nil, err
		}
		return &emptypb.Empty{}, nil
	}
	if ownerUserID != "" {
		return nil, status.Error(codes.Aborted, "the service was claimed by another user")
	}
	err = s.daemon.configureWorkingDirectoryLocked(userWorkingDirectory(identity.UserID))
	if err != nil {
		return nil, err
	}
	err = s.daemon.preparePlatformOwnerLocked(identity)
	if err != nil {
		return nil, err
	}
	err = saveOwner(identity.UserID, identity.SessionID)
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *desktopService) TakeOverService(ctx context.Context, empty *emptypb.Empty) (*emptypb.Empty, error) {
	identity, err := peerIdentityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	s.daemon.lifecycleAccess.Lock()
	if s.daemon.closed {
		s.daemon.lifecycleAccess.Unlock()
		return nil, os.ErrClosed
	}
	ownerUserID, err := loadOwner()
	if err != nil && !os.IsNotExist(err) {
		s.daemon.lifecycleAccess.Unlock()
		return nil, err
	}
	if ownerUserID == "" || ownerUserID == identity.UserID {
		err = s.takeOverServiceLocked(identity, ownerUserID)
		s.daemon.lifecycleAccess.Unlock()
		if err != nil {
			return nil, err
		}
		return &emptypb.Empty{}, nil
	}
	s.daemon.lifecycleAccess.Unlock()
	err = authorizeTakeOver(ctx, identity)
	if err != nil {
		return nil, err
	}
	s.daemon.lifecycleAccess.Lock()
	defer s.daemon.lifecycleAccess.Unlock()
	if s.daemon.closed {
		return nil, os.ErrClosed
	}
	ownerUserID, err = loadOwner()
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	err = s.takeOverServiceLocked(identity, ownerUserID)
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *desktopService) takeOverServiceLocked(identity peerIdentity, ownerUserID string) error {
	var takeOverErr error
	if ownerUserID == identity.UserID {
		err := s.daemon.preparePlatformOwnerLocked(identity)
		if err != nil {
			return err
		}
		return saveOwner(identity.UserID, identity.SessionID)
	}
	if ownerUserID != "" {
		// A stop that COMPLETED but reported a fault must not abort the takeover.
		//
		// stopServiceLocked's error covers two different outcomes: "the stop never
		// started" (loadStartOptions / ResetPlatformOptions failed, the tunnel is still
		// running) and "the stop completed, but the teardown or the bookkeeping
		// reported something" (the instance is gone, WasRunning is already false). The
		// second one must not skip ReleaseOwner, the working-directory switch, the
		// platform owner preparation and saveOwner - the old user's tunnel is already
		// down, so aborting here leaves nobody owning it and the new user's first
		// takeover failing for a stop that did happen.
		//
		// The instance is the reliable discriminator: stopServiceLocked clears it before
		// it tears anything down, and only a stop that began can clear it.
		stopErr := s.daemon.stopServiceLocked(ownerUserID)
		if stopErr != nil && s.daemon.startedService.Instance() != nil {
			return stopErr
		}
		takeOverErr = E.Errors(takeOverErr, stopErr)
		if s.daemon.platform != nil {
			err := s.daemon.platform.ReleaseOwner()
			if err != nil {
				return E.Errors(takeOverErr, err)
			}
		}
	}
	err := s.daemon.configureWorkingDirectoryLocked(userWorkingDirectory(identity.UserID))
	if err != nil {
		return E.Errors(takeOverErr, err)
	}
	err = s.daemon.preparePlatformOwnerLocked(identity)
	if err != nil {
		return E.Errors(takeOverErr, err)
	}
	err = saveOwner(identity.UserID, identity.SessionID)
	if err != nil {
		return E.Errors(takeOverErr, err)
	}
	s.daemon.disconnectPeerConnectionsExcept(identity.UserID)
	// The takeover's own work succeeded; a fault reported by the stop it replaced is
	// still reported, so the caller can surface it without the new owner being left in
	// an unconfigured state.
	return takeOverErr
}

func (s *desktopService) GetSecuritySettings(ctx context.Context, empty *emptypb.Empty) (*SecuritySettings, error) {
	_, err := peerIdentityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	if !insecureModeAvailable() {
		return &SecuritySettings{}, nil
	}
	return &SecuritySettings{
		Available:           true,
		InsecureModeEnabled: s.daemon.insecureModeEnabled(),
	}, nil
}

func (s *desktopService) SetInsecureModeEnabled(ctx context.Context, request *SetInsecureModeEnabledRequest) (*emptypb.Empty, error) {
	identity, err := peerIdentityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	if !insecureModeAvailable() {
		return nil, status.Error(codes.FailedPrecondition, "insecure mode is not available on this platform")
	}
	err = authorizeSetInsecureMode(ctx, identity, request.Enabled)
	if err != nil {
		return nil, err
	}
	s.daemon.lifecycleAccess.Lock()
	defer s.daemon.lifecycleAccess.Unlock()
	if s.daemon.closed {
		return nil, os.ErrClosed
	}
	wasEnabled := s.daemon.insecureModeEnabled()
	err = updateDaemonSettings(workingDirectory, func(settings *daemonSettings) {
		settings.InsecureModeEnabled = request.Enabled
	})
	if err != nil {
		return nil, err
	}
	if wasEnabled && !request.Enabled && s.daemon.startedService.Instance() != nil {
		var ownerUserID string
		ownerUserID, err = loadOwner()
		if err != nil {
			return nil, err
		}
		// The setting is already persisted above, so a stop that COMPLETED with a fault
		// must not be reported as a failed settings change: the caller would retry, the
		// retry would find no instance and answer success, and the user would see a
		// failure followed by a silent no-op. Only a stop that never started (the tunnel
		// is still running, so the setting did not take effect) is a real error here.
		stopErr := s.daemon.stopServiceLocked(ownerUserID)
		if stopErr != nil && s.daemon.startedService.Instance() != nil {
			return nil, stopErr
		}
		if stopErr != nil {
			// The setting and the stop both took effect, so the RPC succeeds; the fault would
			// otherwise disappear entirely, because this path has nothing left to report it through.
			s.daemon.logger.Warn("stopping the service after disabling insecure mode: ", stopErr)
		}
	}
	return &emptypb.Empty{}, nil
}

func (s *desktopService) SetLocale(ctx context.Context, request *SetLocaleRequest) (*emptypb.Empty, error) {
	_, err := peerIdentityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	if !locale.Set(request.Locale) {
		return nil, status.Error(codes.InvalidArgument, "unsupported locale: "+request.Locale)
	}
	err = updateDaemonSettings(workingDirectory, func(settings *daemonSettings) {
		settings.Locale = request.Locale
	})
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (d *Daemon) cleanFailedStartLocked(ownerUserID string, options startOptions, startError error) error {
	var platformError error
	if d.platform != nil {
		platformError = d.platform.ResetPlatformOptions()
	}
	if d.startedService.Instance() != nil {
		_ = d.startedService.CloseService()
	}
	directory := userWorkingDirectory(ownerUserID)
	crashReportError := tagUnownedReports(filepath.Join(directory, crashReportsDirectoryName), ownerUserID)
	oomReportError := tagUnownedReports(filepath.Join(directory, oomReportsDirectoryName), ownerUserID)
	options.WasRunning = false
	snapshotError := saveStartOptions(ownerUserID, options)
	return E.Errors(startError, platformError, crashReportError, oomReportError, snapshotError)
}

func (s *desktopService) GetWorkingDirectory(ctx context.Context, empty *emptypb.Empty) (*WorkingDirectoryInfo, error) {
	identity, err := peerIdentityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	s.daemon.lifecycleAccess.Lock()
	defer s.daemon.lifecycleAccess.Unlock()
	ownerUserID, err := loadOwner()
	if err != nil {
		return nil, err
	}
	if ownerUserID != identity.UserID {
		return nil, status.Error(codes.PermissionDenied, "the service is owned by another user")
	}
	directory := userWorkingDirectory(identity.UserID)
	size, err := directorySize(directory)
	if err != nil {
		return nil, err
	}
	return &WorkingDirectoryInfo{
		Path: directory,
		Size: size,
	}, nil
}

func (s *desktopService) DestroyWorkingDirectory(ctx context.Context, empty *emptypb.Empty) (*emptypb.Empty, error) {
	identity, err := peerIdentityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	s.daemon.lifecycleAccess.Lock()
	defer s.daemon.lifecycleAccess.Unlock()
	if s.daemon.closed {
		return nil, os.ErrClosed
	}
	if s.daemon.startedService.Instance() != nil {
		return nil, status.Error(codes.FailedPrecondition, "the service must be stopped before destroying the working directory")
	}
	ownerUserID, err := loadOwner()
	if err != nil {
		return nil, err
	}
	if ownerUserID != identity.UserID {
		return nil, status.Error(codes.PermissionDenied, "the service is owned by another user")
	}
	directory := userWorkingDirectory(identity.UserID)
	err = s.daemon.configureWorkingDirectoryLocked(workingDirectory)
	if err != nil {
		return nil, err
	}
	err = os.RemoveAll(directory)
	if err != nil {
		restoreError := s.daemon.configureWorkingDirectoryLocked(directory)
		return nil, E.Errors(err, restoreError)
	}
	err = s.daemon.configureWorkingDirectoryLocked(directory)
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func directorySize(root string) (int64, error) {
	var size int64
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		size += info.Size()
		return nil
	})
	if err != nil {
		return 0, err
	}
	return size, nil
}
