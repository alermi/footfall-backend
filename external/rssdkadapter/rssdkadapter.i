%module(directors="1") rssdkadapter

%{

#include "RSParameter.h"
#include "RSMedia.h"
#include "RSSDKWrapper.h"
#include "json.h"
#include <map>
#include <mutex>
#include <iostream>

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
        std::cout << "handler_helper swig function called" << std::endl;
        handler_map_mutex.lock();
        auto it = handler_map.find(user_param);
        if(it == handler_map.end() || it->second == NULL) {
            std::cerr << "WARNING: handler_ptr is NULL on connection callback" << std::endl;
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
        std::cout << "alarm_callback_fun swig function called" << std::endl;
        if(alarm_type != NULL) {
            std::cout << "alarm type: " << alarm_type << std::endl;
        } else {
            std::cerr << "alarm type is NULL" << std::endl;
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
    std::cout << "rs_device_login_wrapper swig function called" << std::endl;
                  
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
    handler_map[user_param] = connection_callback;
    handler_map_mutex.unlock();
    rs_error_code errorCode = rs_device_login(deviceId, param.c_str(), handler_helper, alarm_callback_fun, user_param);
    connection_callback = NULL;
    return errorCode;

}
%}
%inline %{
    rs_error_code rs_sdk_wrapper_init_wrapper(const char* param) {
        std::cout << "rs_sdk_wrapper_init_wrapper swig function called" << std::endl;

        if(param != NULL && strlen(param) == 0) {
            return rs_sdk_wrapper_init(NULL);
        }
        return rs_sdk_wrapper_init(param);
    }
%}


%inline %{
    rs_error_code rs_sdk_wrapper_uninit_wrapper(const char* param) {
        std::cout << "rs_sdk_wrapper_uninit_wrapper swig function called" << std::endl;

        if(param != NULL && strlen(param) == 0) {
            return rs_sdk_wrapper_uninit(NULL);
        }
        return rs_sdk_wrapper_uninit(param);
    }
%}

%inline %{
rs_error_code rs_device_logout_wrapper(device_id deviceId) {
    rs_error_code errorCode = rs_device_logout(deviceId);
    handler_map_mutex.lock();
    handler_map.erase(deviceId);
    handler_map_mutex.unlock();
    return errorCode;
}
%}