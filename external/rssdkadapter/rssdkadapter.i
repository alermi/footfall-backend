%module(directors="1") rssdkadapter

%{

#include "RSParameter.h"
#include "RSMedia.h"
#include "RSSDKWrapper.h"
#include "json.h"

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
    static ConnectionCallbackAbstract *handler_ptr = NULL;
    static void handler_helper(const char* param, void* user_param) {
        printf("handler_helper swig function called\n");
        fflush(stdout);
        if(handler_ptr == NULL) {
            printf("WARNING: handler_ptr is NULL on connection callback\n");
            fflush(stdout);
            return;
        }
        handler_ptr->handle(param, user_param);
    }
    // TODO: Multi threading task
    // If desired, handler_ptr above could be changed to a thread-local variable in order to make thread-safe

    static void RSNET_CALL alarm_callback_fun(const char* alarm_type, const char* param, void* user_param) {
        printf("alarm_callback_fun swig function called\n");
        fflush(stdout);
        if(alarm_type != NULL) {
            printf("alarm type: %s\n", alarm_type);
            fflush(stdout);
        } else {
            printf("alarm type is NULL\n");
            fflush(stdout);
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
    printf("rs_device_login_wrapper swig function called\n");
    fflush(stdout);
                  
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

    handler_ptr = connection_callback;
    rs_error_code errorCode = rs_device_login(deviceId, param.c_str(), handler_helper, alarm_callback_fun, user_param);
    connection_callback = NULL;
    return errorCode;

}
%}
%inline %{
    rs_error_code rs_sdk_wrapper_init_wrapper(const char* param) {
        printf("rs_sdk_wrapper_init_wrapper swig function called\n");
        fflush(stdout);

        if(param != NULL && strlen(param) == 0) {
            return rs_sdk_wrapper_init(NULL);
        }
        return rs_sdk_wrapper_init(param);
    }
%}


%inline %{
    rs_error_code rs_sdk_wrapper_uninit_wrapper(const char* param) {
        printf("rs_sdk_wrapper_uninit_wrapper swig function called\n");
        fflush(stdout);

        if(param != NULL && strlen(param) == 0) {
            return rs_sdk_wrapper_uninit(NULL);
        }
        return rs_sdk_wrapper_uninit(param);
    }
%}