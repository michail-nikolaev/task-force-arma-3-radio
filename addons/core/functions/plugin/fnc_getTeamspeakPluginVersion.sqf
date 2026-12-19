#include "script_component.hpp"

/*
  Name: TFAR_fnc_getTeamspeakPluginVersion

  Author: Dedmen
    Returns TeamSpeak Plugin version.

  Arguments:
    None

  Return Value:
    version <STRING>

  Example:
    call TFAR_fnc_getTeamspeakPluginVersion;

  Public: Yes
*/

GVAR(voiceExtension) callExtension "TS_INFO	VERSION"
