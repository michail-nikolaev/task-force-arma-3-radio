#include "script_component.hpp"

/*
  Name: TFAR_fnc_applyVoiceBackend

  Author: ilbinek
    Directs the plugin calls to the extension of the voice backend chosen in the settings.
    Tells the TBDSpeak extension where its client listens.
    If the backend changed while a mission is running, hands over from the old one to the new one.

  Arguments:
    None

  Return Value:
    None

  Example:
    call TFAR_fnc_applyVoiceBackend;

  Public: No
*/

//CBA runs the settings scripts one by one, before the last setting has its value. CBA_settingsInitialized calls this again.
if (!hasInterface || !GVAR(SettingsInitialized)) exitWith {};
if (!isMultiplayer && !is3DENMultiplayer) exitWith {};

private _extension = ["task_force_radio_pipe", "tbdspeak_bridge"] select (TFAR_voiceBackend == 1);

//Arma loads an extension on its first call, so this must not run for TeamSpeak users
if (_extension == "tbdspeak_bridge") then {
    private _reply = (_extension callExtension ["setEndpoint", [TFAR_tbdspeakAddress, round TFAR_tbdspeakPort]]) select 0;
    if (_reply == "OK") exitWith {};

    if (_reply == "") then { //No such extension
        _reply = localize LSTRING(tbdspeak_not_loaded);
    };
    diag_log text format ["[TFAR] TBDSpeak extension: %1", _reply];
    [parseText _reply, 10] call TFAR_fnc_showHint;
};

if (_extension == GVAR(voiceExtension)) exitWith {};

private _inMission = getClientStateNumber == 10 && {!isNil "TFAR_currentUnit"};

if (_inMission) then {
    TFAR_currentUnit call TFAR_fnc_releaseAllTangents;

    //Old backend leaves the radio channel. Delayed because MISSIONEND clears the TeamSpeak extension's queue,
    //which would drop the tangent release from above and make the plugin ignore the next press
    [{
        params ["_oldExtension"];
        if (_oldExtension == GVAR(voiceExtension)) exitWith {}; //Already switched back
        _oldExtension callExtension "MISSIONEND~";
    }, [GVAR(voiceExtension)], 0.5] call CBA_fnc_waitAndExecute;
};

GVAR(voiceExtension) = _extension;

if (!_inMission) exitWith {};

private _sendConfig = {
    params ["_extension"];
    if (_extension != GVAR(voiceExtension)) exitWith {}; //Switched again while waiting
    call TFAR_fnc_sendPluginConfig;
    ["TFAR_ConfigRefresh", []] call CBA_fnc_localEvent; //Resends the radio towers
};

if (_extension != "tbdspeak_bridge") exitWith {[_extension] call _sendConfig};

//The TBDSpeak extension connects in the background and keeps only the last SETCFG sent before that. Without waiting, the
//full config would only arrive with the next data frame, up to TFAR_FAR_PLAYER_UPDATE_TIME later.
//If it takes longer than the timeout, that data frame requests the config.
[{
    params ["_extension"];
    _extension != GVAR(voiceExtension) || {call TFAR_fnc_isTeamSpeakPluginEnabled}
}, _sendConfig, [_extension], 10] call CBA_fnc_waitUntilAndExecute;
