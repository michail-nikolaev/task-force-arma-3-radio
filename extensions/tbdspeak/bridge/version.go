package main

// versionPrefix is what RVExtensionVersion reports to Arma, ahead of the
// number. The TBDSpeak client recognises its own extension by it, in this DLL
// and in the older builds that replaced task_force_radio_pipe_x64.dll, so it
// must never change. main_test.go holds it to that.
const versionPrefix = "TBDSpeak-TFAR"

// buildVersion is the DLL's own version, and it is a constant on purpose.
//
// Every distinct DLL binary needs a BattlEye whitelist pass, so this DLL is
// built to rarely need changing: it forwards callExtension strings verbatim
// over the extension link (../extlink) and knows nothing about TFAR. Bump this
// when, and only when, the code under bridge/ or extlink/ changes; that is also
// the moment to submit the new binary to BattlEye.
const buildVersion = "3.0.0"

var version = versionPrefix + " " + buildVersion
