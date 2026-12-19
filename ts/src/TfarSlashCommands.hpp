#pragma once

// Handler bodies of the "/tfar ..." console commands, dispatched from ts3plugin_processCommand in Teamspeak.cpp.
// The ts3plugin_processCommand entry point (token parse, allowDebugging gate, dispatch) stays in Teamspeak.cpp.
namespace TfarSlashCommands {
    //Each returns 0 = "plugin handled command", 1 = "not handled" (the contract ts3plugin_processCommand forwards to TS3).
    int writeDiagDump();
    int writePosDump();
    int writeFullDiagDump(const char* command);
    int resetFilters();
    int runDebugUi();
}
