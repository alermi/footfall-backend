%module(directors="1") rssdkadapter

%{

#include "RSParameter.h"
#include "RSMedia.h"
#include "RSSDKWrapper.h"
#include "json.h"
#include <map>
#include <mutex>
#include <iostream>
#include <ctime>
#include <string>
#include <sstream>
#include <cstdint>

static std::string CurrentTimestamp() {
    std::time_t now = std::time(nullptr);
    std::tm tm_info;
#if defined(_WIN32)
    localtime_s(&tm_info, &now);
#else
    localtime_r(&now, &tm_info);
#endif
    char buffer[20];
    if (std::strftime(buffer, sizeof(buffer), "%Y-%m-%d %H:%M:%S", &tm_info) == 0) {
        return std::string("1970-01-01 00:00:00");
    }
    return std::string(buffer);
}

static void LogInfo(const std::string& message) {
    std::cout << "[" << CurrentTimestamp() << "] " << message << std::endl;
    // std::cout.flush();
}

static void LogError(const std::string& message) {
    std::cerr << "[" << CurrentTimestamp() << "] " << message << std::endl;
    // std::cerr.flush();
}

static std::string PointerToString(const void* ptr) {
    if (ptr == nullptr) {
        return "nullptr";
    }
    std::ostringstream oss;
    oss << (uintptr_t)ptr;
    return oss.str();
}

%}

%apply int { rs_error_code };

%include "std_string.i"
%include "RSSDKWrapper.h"

%feature("director") ConnectionCallbackAbstract; 
%inline %{
    class ConnectionCallbackAbstract {
        public:
            virtual void handle(const char* param, void* user_param) = 0;
            ConnectionCallbackAbstract() {};
            virtual ~ConnectionCallbackAbstract() {};
    };
    class ConnectionCallbackCpp : public ConnectionCallbackAbstract{

    };
%}


%{
    //TODO: Decide if this should be thread_local or not
    static std::map<void*, ConnectionCallbackAbstract*> handler_map;
    static std::mutex handler_map_mutex;
    static void handler_helper(const char* param, void* user_param) {
        LogInfo("handler_helper swig function called");
        handler_map_mutex.lock();
        auto it = handler_map.find(user_param);
        if(it == handler_map.end() || it->second == NULL) {
            LogError("WARNING: handler_ptr is NULL on connection callback");
            handler_map_mutex.unlock();
            return;
        }
        ConnectionCallbackAbstract* cb = it->second;
        handler_map_mutex.unlock();
        cb->handle(param, user_param);
    }
    // TODO: Multi threading task
    // If desired, handler_ptr above could be changed to a thread-local variable in order to make thread-safe

    static void RSNET_CALL alarm_callback_fun(const char* alarm_type, const char* param, void* user_param) {
        LogInfo("alarm_callback_fun swig function called");
        if(alarm_type != NULL) {
            std::ostringstream oss;
            oss << "alarm type: " << alarm_type;
            LogInfo(oss.str());
        } else {
            LogError("alarm type is NULL");
        }
        if(param != NULL) {
            std::ostringstream oss;
            oss << "alarm param: " << param;
            LogInfo(oss.str());
        } else {
            LogError("alarm param is NULL");
        }
        {
            std::ostringstream oss;
            oss << "alarm user_param: " << PointerToString(user_param);
            LogInfo(oss.str());
        }
        //TODO: Implement the alarm callback function if needed
        return;
    }
%}

//TODO: Read the memory nuances in https://www.swig.org/Doc3.0/Go.html#Go_director_classes (23.4.7.7 Memory management with runtime.SetFinalizer)
// Currently there is probably a memory leak in the callback function
%inline %{
rs_error_code rs_device_login_wrapper(device_id deviceId,
                                    ConnectionCallbackAbstract* connection_callback,
                                    std::string ipOrId,
                                    int port,
                                    std::string user,
                                    std::string password,
                                    std::string ddnsIdServerAddr,
                                    std::string p2pType,
                                    std::string oemType,
                                    std::string protocol,
                                    void* user_param) {
    {
        std::ostringstream oss;
        oss << "rs_device_login_wrapper swig function called with user_param: " << PointerToString(user_param);
        LogInfo(oss.str());
    }
                  
    Json::Value value;
    value.clear();
    value["ip or id"] = ipOrId;
    value["port"] = port;
    value["user"] = user;
    value["password"] = password;
    value["ddns id server addr"] = ddnsIdServerAddr;
    value["p2p type"] = p2pType;
    value["oem type"] = oemType;
    value["protocol"] = protocol;

    Json::StreamWriterBuilder writer;
    std::string param = Json::writeString(writer, value);

    handler_map_mutex.lock();
    //TODO: Check if there is an existing entry
    ConnectionCallbackAbstract* existingCallback = handler_map[user_param];
    if (existingCallback) {
        std::ostringstream oss;
        oss << "ERROR: The callback already exist in login. Overwriting. User param: " << PointerToString(user_param);
        LogError(oss.str());
    }
    handler_map[user_param] = connection_callback;
    handler_map_mutex.unlock();
    rs_error_code errorCode = rs_device_login(deviceId, param.c_str(), handler_helper, alarm_callback_fun, user_param);
    connection_callback = NULL;
    return errorCode;

}
%}
%inline %{
    rs_error_code rs_sdk_wrapper_init_wrapper(const char* param) {
        LogInfo("rs_sdk_wrapper_init_wrapper swig function called");

        if(param != NULL && strlen(param) == 0) {
            return rs_sdk_wrapper_init(NULL);
        }
        return rs_sdk_wrapper_init(param);
    }
%}


%inline %{
    rs_error_code rs_sdk_wrapper_uninit_wrapper(const char* param) {
        LogInfo("rs_sdk_wrapper_uninit_wrapper swig function called");

        if(param != NULL && strlen(param) == 0) {
            return rs_sdk_wrapper_uninit(NULL);
        }
        return rs_sdk_wrapper_uninit(param);
    }
%}

%inline %{
rs_error_code rs_device_logout_wrapper(device_id deviceId) {
    rs_error_code errorCode = rs_device_logout(deviceId);
    if(errorCode != 0) {
        std::ostringstream oss;
        oss << "ERROR: rs_device_logout returned error code for device id: " << PointerToString(deviceId) << " Error code: " << errorCode;
        LogError(oss.str());
    }
    handler_map_mutex.lock();
    handler_map.erase(deviceId);
    handler_map_mutex.unlock();
    return errorCode;
}
%}