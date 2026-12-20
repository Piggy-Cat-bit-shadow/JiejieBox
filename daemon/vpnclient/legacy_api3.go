package vpnclient

import (
	"context"
	"sort"
	"unicode/utf8"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/experimental/locale"
	E "github.com/sagernet/sing/common/exceptions"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

const (
	legacySubmitOpenConnectAuthFormMethod = "/daemon.StartedService/SubmitOpenConnectAuthForm"
	legacyCancelOpenConnectAuthFormMethod = "/daemon.StartedService/CancelOpenConnectAuthForm"
)

type legacyWireField struct {
	number protowire.Number
	typ    protowire.Type
	bytes  []byte
	varint uint64
}

func parseLegacyWireFields(data []byte) ([]legacyWireField, error) {
	var fields []legacyWireField
	for len(data) > 0 {
		number, typ, n := protowire.ConsumeTag(data)
		if n < 0 {
			return nil, protowire.ParseError(n)
		}
		if number < 1 {
			return nil, E.New("invalid protobuf field number")
		}
		data = data[n:]
		field := legacyWireField{number: number, typ: typ}
		switch typ {
		case protowire.VarintType:
			value, m := protowire.ConsumeVarint(data)
			if m < 0 {
				return nil, protowire.ParseError(m)
			}
			field.varint = value
			data = data[m:]
		case protowire.Fixed32Type:
			_, m := protowire.ConsumeFixed32(data)
			if m < 0 {
				return nil, protowire.ParseError(m)
			}
			data = data[m:]
		case protowire.Fixed64Type:
			_, m := protowire.ConsumeFixed64(data)
			if m < 0 {
				return nil, protowire.ParseError(m)
			}
			data = data[m:]
		case protowire.BytesType:
			value, m := protowire.ConsumeBytes(data)
			if m < 0 {
				return nil, protowire.ParseError(m)
			}
			field.bytes = value
			data = data[m:]
		default:
			m := protowire.ConsumeFieldValue(number, typ, data)
			if m < 0 {
				return nil, protowire.ParseError(m)
			}
			data = data[m:]
		}
		fields = append(fields, field)
	}
	return fields, nil
}

func legacyFieldBytes(fields []legacyWireField, number protowire.Number) ([]byte, bool) {
	for _, field := range fields {
		if field.number == number && field.typ == protowire.BytesType {
			return field.bytes, true
		}
	}
	return nil, false
}

func legacyStringField(fields []legacyWireField, number protowire.Number) (string, bool) {
	value, loaded := legacyFieldBytes(fields, number)
	if !loaded || !utf8.Valid(value) {
		return "", false
	}
	return string(value), true
}

func newRawLegacyStatusReceive(
	ctx context.Context,
	conn grpc.ClientConnInterface,
	method string,
	decode func([]byte) ([]*daemon.VPNEndpointStatus, error),
) (legacyStatusReceive, error) {
	stream, err := conn.NewStream(ctx, &grpc.StreamDesc{ServerStreams: true}, method)
	if err != nil {
		return nil, err
	}
	if err = stream.SendMsg(&emptypb.Empty{}); err != nil {
		return nil, err
	}
	if err = stream.CloseSend(); err != nil {
		return nil, err
	}
	return func() ([]*daemon.VPNEndpointStatus, error) {
		raw := &emptypb.Empty{}
		if err := stream.RecvMsg(raw); err != nil {
			return nil, err
		}
		return decode(raw.ProtoReflect().GetUnknown())
	}, nil
}

func invokeRawLegacyUnary(ctx context.Context, conn grpc.ClientConnInterface, method string, payload []byte) error {
	request := &emptypb.Empty{}
	request.ProtoReflect().SetUnknown(payload)
	return conn.Invoke(ctx, method, request, &emptypb.Empty{})
}

func appendLegacyStringField(dst []byte, number protowire.Number, value string) []byte {
	dst = protowire.AppendTag(dst, number, protowire.BytesType)
	return protowire.AppendString(dst, value)
}

func encodeLegacyOpenConnectAuthFormSubmission(request *daemon.VPNAuthResponseSubmission) []byte {
	var payload []byte
	payload = appendLegacyStringField(payload, 1, request.EndpointTag)
	payload = appendLegacyStringField(payload, 2, request.ChallengeID)
	values := request.GetForm().GetValues()
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		var entry []byte
		entry = appendLegacyStringField(entry, 1, key)
		entry = appendLegacyStringField(entry, 2, values[key])
		payload = protowire.AppendTag(payload, 3, protowire.BytesType)
		payload = protowire.AppendBytes(payload, entry)
	}
	return payload
}

func encodeLegacyOpenConnectAuthFormCancel(request *daemon.VPNAuthChallengeCancel) []byte {
	var payload []byte
	payload = appendLegacyStringField(payload, 1, request.EndpointTag)
	payload = appendLegacyStringField(payload, 2, request.ChallengeID)
	return payload
}

type legacyOpenConnectForm struct {
	id      string
	banner  string
	message string
	error   string
	url     string
	fields  []*daemon.VPNAuthFormField
}

func legacyOpenConnectFormNonEmpty(form *legacyOpenConnectForm) bool {
	return form.id != "" || form.banner != "" || form.message != "" || form.error != "" || form.url != "" || len(form.fields) > 0
}

func legacyOpenConnectFormFieldValid(data []byte) bool {
	fields, err := parseLegacyWireFields(data)
	if err != nil {
		return false
	}
	for _, field := range fields {
		if field.typ != protowire.BytesType || field.number < 1 || field.number > 6 {
			return false
		}
		if field.number == 6 {
			options, err := parseLegacyWireFields(field.bytes)
			if err != nil {
				return false
			}
			for _, option := range options {
				if option.typ != protowire.BytesType || option.number < 1 || option.number > 2 {
					return false
				}
			}
		}
	}
	return true
}

func parseLegacyOpenConnectFormV3(data []byte) (*legacyOpenConnectForm, bool) {
	fields, err := parseLegacyWireFields(data)
	if err != nil {
		return nil, false
	}
	form := &legacyOpenConnectForm{}
	for _, field := range fields {
		if field.typ != protowire.BytesType {
			return nil, false
		}
		if field.number < 1 || field.number > 6 {
			return nil, false
		}
		if field.number == 6 {
			if !legacyOpenConnectFormFieldValid(field.bytes) {
				return nil, false
			}
			var formField daemon.VPNAuthFormField
			if err = proto.Unmarshal(field.bytes, &formField); err != nil {
				return nil, false
			}
			form.fields = append(form.fields, &formField)
			continue
		}
		if !utf8.Valid(field.bytes) {
			return nil, false
		}
		switch field.number {
		case 1:
			form.id = string(field.bytes)
		case 2:
			form.banner = string(field.bytes)
		case 3:
			form.message = string(field.bytes)
		case 4:
			form.error = string(field.bytes)
		case 5:
			form.url = string(field.bytes)
		}
	}
	return form, true
}

func legacyOpenConnectFormToChallenge(form *legacyOpenConnectForm) *daemon.OpenConnectAuthChallenge {
	challenge := &daemon.OpenConnectAuthChallenge{
		Id:      form.id,
		Banner:  form.banner,
		Message: form.message,
		Error:   form.error,
	}
	if len(form.fields) > 0 {
		challenge.Challenge = &daemon.OpenConnectAuthChallenge_Form{Form: &daemon.VPNAuthForm{Fields: form.fields}}
	}
	return challenge
}

func legacyOpenConnectChallengeValid(data []byte) bool {
	fields, err := parseLegacyWireFields(data)
	if err != nil || len(fields) == 0 {
		return false
	}
	for _, field := range fields {
		if field.typ != protowire.BytesType || field.number < 1 || field.number > 6 {
			return false
		}
	}
	if form, loaded := parseLegacyOpenConnectFormV3(data); loaded && legacyOpenConnectFormNonEmpty(form) {
		return true
	}
	var challenge daemon.OpenConnectAuthChallenge
	if err = proto.Unmarshal(data, &challenge); err == nil &&
		(challenge.Id != "" || challenge.Banner != "" || challenge.Message != "" || challenge.Error != "" || challenge.Challenge != nil) {
		return true
	}
	return false
}

func legacyOpenConnectUsesOldLayout(fields []legacyWireField) bool {
	field3, hasField3 := legacyFieldBytes(fields, 3)
	if hasField3 {
		if form, loaded := parseLegacyOpenConnectFormV3(field3); loaded && legacyOpenConnectFormNonEmpty(form) {
			return true
		}
		return false
	}
	if _, hasField6 := legacyFieldBytes(fields, 6); hasField6 {
		return false
	}
	if field5, hasField5 := legacyFieldBytes(fields, 5); hasField5 {
		if legacyTunnelInfoValid(field5) {
			return true
		}
		return false
	}
	if field4, hasField4 := legacyFieldBytes(fields, 4); hasField4 {
		return !legacyOpenConnectChallengeValid(field4)
	}
	return false
}

func legacyBrowserURLLooksReal(url string) bool {
	return len(url) > 7 && (url[:7] == "http://" || (len(url) > 8 && url[:8] == "https://"))
}

func legacyOpenConnectChallengeIsOldForm(fields []legacyWireField) bool {
	field5, hasField5 := legacyFieldBytes(fields, 5)
	if hasField5 {
		if len(field5) == 0 {
			return false
		}
		if utf8.Valid(field5) {
			var form daemon.VPNAuthForm
			if err := proto.Unmarshal(field5, &form); err != nil || len(form.Fields) == 0 {
				return true
			}
		}
		return false
	}
	var field6Entries [][]byte
	for _, field := range fields {
		if field.number == 6 && field.typ == protowire.BytesType {
			field6Entries = append(field6Entries, field.bytes)
		}
	}
	if len(field6Entries) == 0 {
		return false
	}
	if len(field6Entries) > 1 {
		return true
	}
	if !legacyOpenConnectFormFieldValid(field6Entries[0]) {
		return false
	}
	var formField daemon.VPNAuthFormField
	if err := proto.Unmarshal(field6Entries[0], &formField); err != nil || formField.SubmissionKey == "" {
		return false
	}
	var browser daemon.OpenConnectBrowserRequest
	if err := proto.Unmarshal(field6Entries[0], &browser); err == nil && legacyBrowserURLLooksReal(browser.Url) {
		return false
	}
	return true
}

func decodeLegacyOpenConnectAuthChallenge(data []byte) (*daemon.OpenConnectAuthChallenge, string, error) {
	fields, err := parseLegacyWireFields(data)
	if err != nil {
		return nil, "", err
	}
	if legacyOpenConnectChallengeIsOldForm(fields) {
		form, loaded := parseLegacyOpenConnectFormV3(data)
		if !loaded {
			return nil, "", E.New("invalid API 3 OpenConnect auth form")
		}
		return legacyOpenConnectFormToChallenge(form), form.url, nil
	}
	var challenge daemon.OpenConnectAuthChallenge
	if err = proto.Unmarshal(data, &challenge); err != nil {
		form, loaded := parseLegacyOpenConnectFormV3(data)
		if !loaded {
			return nil, "", err
		}
		return legacyOpenConnectFormToChallenge(form), form.url, nil
	}
	return &challenge, "", nil
}

func legacyTunnelInfoValid(data []byte) bool {
	fields, err := parseLegacyWireFields(data)
	if err != nil || len(fields) == 0 {
		return false
	}
	for _, field := range fields {
		if field.number < 1 || field.number > 9 {
			return false
		}
		if field.number == 7 || field.number == 8 {
			if field.typ != protowire.VarintType {
				return false
			}
		} else if field.typ != protowire.BytesType {
			return false
		}
	}
	return true
}

func legacyOpenVPNChallengeValid(data []byte) bool {
	fields, err := parseLegacyWireFields(data)
	if err != nil || len(fields) == 0 {
		return false
	}
	for _, field := range fields {
		if field.number < 1 || field.number > 9 {
			return false
		}
		if field.number == 7 || field.number == 9 {
			if field.typ != protowire.VarintType {
				return false
			}
		} else if field.typ != protowire.BytesType {
			return false
		}
	}
	return true
}

func decodeLegacyOpenConnectStatus(raw []byte, selectedLocale *locale.Locale) ([]*daemon.VPNEndpointStatus, error) {
	fields, err := parseLegacyWireFields(raw)
	if err != nil {
		return nil, E.Cause(err, "decode API 3 OpenConnect status")
	}
	var endpoints []*daemon.VPNEndpointStatus
	for _, field := range fields {
		if field.number != 1 || field.typ != protowire.BytesType {
			continue
		}
		endpoint, err := decodeLegacyOpenConnectEndpoint(field.bytes, selectedLocale)
		if err != nil {
			return nil, err
		}
		endpoints = append(endpoints, endpoint)
	}
	return endpoints, nil
}

func decodeLegacyOpenConnectEndpoint(raw []byte, selectedLocale *locale.Locale) (*daemon.VPNEndpointStatus, error) {
	fields, err := parseLegacyWireFields(raw)
	if err != nil {
		return nil, E.Cause(err, "decode API 3 OpenConnect endpoint")
	}
	endpointTag, _ := legacyStringField(fields, 1)
	state, _ := legacyStringField(fields, 2)
	var stateText string
	var errorText string
	var tunnelInfo *daemon.OpenConnectTunnelInfo
	var challenge *daemon.OpenConnectAuthChallenge
	var legacyURL string
	if legacyOpenConnectUsesOldLayout(fields) {
		if field3, loaded := legacyFieldBytes(fields, 3); loaded {
			form, formLoaded := parseLegacyOpenConnectFormV3(field3)
			if !formLoaded {
				return nil, E.New("invalid API 3 OpenConnect auth form")
			}
			challenge = legacyOpenConnectFormToChallenge(form)
			legacyURL = form.url
		}
		errorText, _ = legacyStringField(fields, 4)
		if field5, loaded := legacyFieldBytes(fields, 5); loaded {
			tunnelInfo = &daemon.OpenConnectTunnelInfo{}
			if err = proto.Unmarshal(field5, tunnelInfo); err != nil {
				return nil, E.Cause(err, "decode API 3 OpenConnect tunnel")
			}
		}
	} else {
		stateText, _ = legacyStringField(fields, 3)
		if field4, loaded := legacyFieldBytes(fields, 4); loaded && len(field4) > 0 {
			challenge, legacyURL, err = decodeLegacyOpenConnectAuthChallenge(field4)
			if err != nil {
				return nil, E.Cause(err, "decode API 3 OpenConnect challenge")
			}
		}
		errorText, _ = legacyStringField(fields, 5)
		if field6, loaded := legacyFieldBytes(fields, 6); loaded {
			tunnelInfo = &daemon.OpenConnectTunnelInfo{}
			if err = proto.Unmarshal(field6, tunnelInfo); err != nil {
				return nil, E.Cause(err, "decode API 3 OpenConnect tunnel")
			}
		}
	}
	if stateText == "" {
		stateText = selectedLocale.VPNStateText(state)
	}
	endpoint := &daemon.OpenConnectEndpointStatus{
		EndpointTag:   endpointTag,
		State:         state,
		StateText:     stateText,
		Error:         errorText,
		AuthChallenge: challenge,
		TunnelInfo:    tunnelInfo,
	}
	converted := fromOpenConnect(endpoint, selectedLocale)
	if legacyURL != "" && converted.AuthChallenge != nil {
		if converted.AuthChallenge.GetForm() == nil && converted.AuthChallenge.GetBrowser() == nil {
			converted.AuthChallenge.Challenge = &daemon.VPNAuthChallenge_OpenURL{OpenURL: legacyURL}
		}
	}
	return converted, nil
}

func decodeLegacyOpenVPNStatus(raw []byte, selectedLocale *locale.Locale) ([]*daemon.VPNEndpointStatus, error) {
	fields, err := parseLegacyWireFields(raw)
	if err != nil {
		return nil, E.Cause(err, "decode API 3 OpenVPN status")
	}
	var endpoints []*daemon.VPNEndpointStatus
	for _, field := range fields {
		if field.number != 1 || field.typ != protowire.BytesType {
			continue
		}
		endpoint, err := decodeLegacyOpenVPNEndpoint(field.bytes, selectedLocale)
		if err != nil {
			return nil, err
		}
		endpoints = append(endpoints, endpoint)
	}
	return endpoints, nil
}

func decodeLegacyOpenVPNEndpoint(raw []byte, selectedLocale *locale.Locale) (*daemon.VPNEndpointStatus, error) {
	fields, err := parseLegacyWireFields(raw)
	if err != nil {
		return nil, E.Cause(err, "decode API 3 OpenVPN endpoint")
	}
	legacyLayout := false
	if field3, loaded := legacyFieldBytes(fields, 3); loaded {
		legacyLayout = legacyOpenVPNChallengeValid(field3)
	} else if field4, loaded := legacyFieldBytes(fields, 4); loaded {
		legacyLayout = !legacyOpenVPNChallengeValid(field4)
	} else if field5, loaded := legacyFieldBytes(fields, 5); loaded {
		if _, hasField6 := legacyFieldBytes(fields, 6); !hasField6 {
			legacyLayout = legacyTunnelInfoValid(field5)
		}
	}
	if !legacyLayout {
		var endpoint daemon.OpenVPNEndpointStatus
		if err = proto.Unmarshal(raw, &endpoint); err != nil {
			return nil, E.Cause(err, "decode API 3 OpenVPN endpoint as modern wire")
		}
		if endpoint.StateText == "" {
			endpoint.StateText = selectedLocale.VPNStateText(endpoint.State)
		}
		return fromOpenVPN(&endpoint, selectedLocale), nil
	}
	endpointTag, _ := legacyStringField(fields, 1)
	state, _ := legacyStringField(fields, 2)
	var challenge *daemon.OpenVPNChallenge
	if field3, loaded := legacyFieldBytes(fields, 3); loaded {
		challenge = &daemon.OpenVPNChallenge{}
		if err = proto.Unmarshal(field3, challenge); err != nil {
			return nil, E.Cause(err, "decode API 3 OpenVPN challenge")
		}
	}
	errorText, _ := legacyStringField(fields, 4)
	var tunnelInfo *daemon.OpenVPNTunnelInfo
	if field5, loaded := legacyFieldBytes(fields, 5); loaded {
		tunnelInfo = &daemon.OpenVPNTunnelInfo{}
		if err = proto.Unmarshal(field5, tunnelInfo); err != nil {
			return nil, E.Cause(err, "decode API 3 OpenVPN tunnel")
		}
	}
	endpoint := &daemon.OpenVPNEndpointStatus{
		EndpointTag: endpointTag,
		State:       state,
		StateText:   selectedLocale.VPNStateText(state),
		Challenge:   challenge,
		Error:       errorText,
		TunnelInfo:  tunnelInfo,
	}
	return fromOpenVPN(endpoint, selectedLocale), nil
}
