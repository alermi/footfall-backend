# Holds only the vendor's files, so the image must stay private
FROM scratch
COPY bin/ /bin/
COPY RSMedia.h RSParameter.h RSSDKWrapper.h /
