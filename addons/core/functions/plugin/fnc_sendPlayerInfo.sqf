#include "script_component.hpp"

/*
  Name: TFAR_fnc_sendPlayerInfo

  Author: NKey
    Notifies the plugin about a player

  Arguments:
    0: Unit <OBJECT>
    1: Is unit close to player <BOOL>
    2: Unit name <STRING>

  Return Value:
    None

  Example:
    [player, true, "Guy"] call TFAR_fnc_sendPlayerInfo;

  Public: Yes
*/

params ["_player"];

private _request = _this call TFAR_fnc_preparePositionCoordinates;
private _result = GVAR(voiceExtension) callExtension _request;

_splitResult = _result splitString "";

if (_result != "OK") then {

    if (GVAR(noTSNotConnectedHint) && {_result in ["Not connected to TeamSpeak", "Not connected to TBDSpeak"]}) exitWith {};

    [parseText (_result), 10] call TFAR_fnc_showHint;
    tf_lastError = true;
} else {
    if (tf_lastError) then {
        call TFAR_fnc_hideHint;
        tf_lastError = false;
    };
};

//#TODO this is a bad place to do it, why check every update... 
if !(_player getVariable ["TFAR_killedEHAttached",false]) then {
    _player addEventHandler ["Killed", {(_this select 0) call TFAR_fnc_sendPlayerKilled}];
    _player setVariable ["TFAR_killedEHAttached", true];
};
