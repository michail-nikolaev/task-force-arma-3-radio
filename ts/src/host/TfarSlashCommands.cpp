#include "host/TfarSlashCommands.hpp"
#include "host/Teamspeak.hpp"
#include "core/task_force_radio.hpp"
#include "core/clientDataEffects.hpp"
#include "ts3_functions.h"
#include <chrono>
#include <ctime> // localtime
#include <filesystem>
#include <fstream>
#include <iomanip> // put_time
#include <sstream>
#include <string>

extern struct TS3Functions ts3Functions;

namespace TfarSlashCommands {

int writeDiagDump() {
    std::stringstream diag;
    const auto now = std::chrono::system_clock::now();
    const auto in_time_t = std::chrono::system_clock::to_time_t(now);
    diag << "diag from " << std::put_time(std::localtime(&in_time_t), "%H:%M:%S") << "\n";
    TFAR::getInstance().doDiagReport(diag);
    ts3Functions.printMessageToCurrentTab(diag.str().c_str());
    return 0; /* Plugin handled command */
}

int writePosDump() {
    std::stringstream diag;
    TFAR::getInstance().doTypeDiagReport("pos",diag);
    ts3Functions.printMessageToCurrentTab(diag.str().c_str());
    return 0; /* Plugin handled command */
}

int writeFullDiagDump(const char* command) {
    std::stringstream date;
    const auto now = std::chrono::system_clock::now();
    const auto in_time_t = std::chrono::system_clock::to_time_t(now);
    date << std::put_time(std::localtime(&in_time_t), "%d-%m_%H-%M-%S");
    const auto dateString = date.str();

    auto basePath = std::string(getenv("appdata")) + R"(\TS3Client\logs\)"+ dateString +"\\";
    std::error_code err;

    std::filesystem::create_directories(basePath, err);

    std::filesystem::copy(std::string(getenv("appdata")) + R"(\TS3Client\TFAR_pluginCommands.log)", basePath + "TFAR_pluginCommands.log", err);
    std::filesystem::copy(std::string(getenv("appdata")) + R"(\TS3Client\TFAR_gameCommands.log)", basePath + "TFAR_gameCommands.log", err);

    //Quirk: dir creation + log copies above run before this bail-out - intentional order, do not move the check up
    auto clientDataDir = TFAR::getServerDataDirectory()->getClientDataDirectory(Teamspeak::getCurrentServerConnection());
    if (!clientDataDir) return 1;
    clientDataDir->forEachClient([&basePath](const std::shared_ptr<clientData>& cli) {
        auto messages = std::move(cli->messages);
        cli->offset = 0;
        auto nick = cli->getNickname();
        constexpr auto illegalChars = R"(\/:?"<>|)"sv;
        for (auto it = nick.begin(); it < nick.end(); ++it) {
            if (illegalChars.find(*it) != std::string::npos)
                *it = ' ';
        }

        std::ofstream fs(basePath + "CL_" + nick + ".log");
        for (auto& msg : messages) {
            fs << msg << '\n';
        }

        std::ofstream vdl(basePath + "VDL_" + nick + ".log");
        cli->verboseDataLog(vdl);
    });


    std::stringstream diag;
    diag << "diag from " << dateString << "\n";
    TFAR::getInstance().doDiagReport(diag);

    std::ofstream fsd(basePath + "diag.log");
    fsd << command << "\n" << diag.str() ;

    //Quirk: "pos" stream is appended into diag, so pos.log actually receives the diag content; unused pos kept as-is on purpose - do not "fix"
    std::stringstream pos;
    TFAR::getInstance().doTypeDiagReport("pos", diag);
    std::ofstream fsp(basePath + "pos.log");
    fsp << command << "\n" << diag.str();


    ts3Functions.printMessageToCurrentTab((std::string("TFAR: logged to ")+ basePath).c_str());
    return 0; /* Plugin handled command */
}

int resetFilters() {
    auto clientDataDir = TFAR::getServerDataDirectory()->getClientDataDirectory(Teamspeak::getCurrentServerConnection());
    if (!clientDataDir) return 1;
    clientDataDir->forEachClient([](const std::shared_ptr<clientData>& cli) {
        cli->effects->resetRadioEffect();
        ts3Functions.printMessageToCurrentTab((std::string("TFAR: filter reset ") + cli->getNickname()).c_str());
    });
    return 0; /* Plugin handled command */
}

int runDebugUi() {
    TFAR::debugUI.run();
    return 0; /* Plugin handled command */
}

}
