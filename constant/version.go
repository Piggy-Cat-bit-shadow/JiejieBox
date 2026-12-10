package constant

// Version is the product version embedded by the builder. For release AARs it is injected from
// the frozen release input (SING_BOX_BUILD_VERSION); a development build without that input keeps
// the historical git-describe form.
var Version = "unknown"

// Commit is the producer source revision embedded next to Version. The Android client reads this
// from the loaded Libbox so the revision it displays belongs to the ABI that is actually running,
// not to the first AAR the Gradle variant happened to see. Other build paths leave it "unknown".
var Commit = "unknown"
