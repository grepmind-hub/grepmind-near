# Abashyaka Mobile Application — Official Build Commands

## 1. Development Debug APK (FCM & Google Auth Enabled)

Use this exact command to build the debug APK with full backend API connectivity, FCM OTP test delivery, and Google client ID authentication:

```bash
cd /mnt/d/abashyaka-hub/apps/mobile && /home/grepmind/projects/flutter-setup/develop/flutter/bin/flutter build apk --debug --no-pub --flavor development --dart-define=API_BASE_URL=https://api.abashyaka.com --dart-define=FCM_TEST_OTP_ENABLED=true --dart-define=GOOGLE_SERVER_CLIENT_ID=666331814501-v2vtkg0t27b5ld6edavtqkm8dlkr94l3.apps.googleusercontent.com
```

### Parameter Reference:
- `--flavor development`: Targets the development flavor package (`com.abashyaka.app.dev`) using `google-services.json`.
- `--dart-define=API_BASE_URL=https://api.abashyaka.com`: Points API client to the live Abashyaka API.
- `--dart-define=FCM_TEST_OTP_ENABLED=true`: Enables pre-login FCM device token registration for push OTP delivery.
- `--dart-define=GOOGLE_SERVER_CLIENT_ID=666331814501-v2vtkg0t27b5ld6edavtqkm8dlkr94l3.apps.googleusercontent.com`: Authoritative Google OAuth web server client ID.

## 2. Emulator Installation & Run

```powershell
# Compute SHA-256
Get-FileHash D:\abashyaka-hub\apps\mobile\build\app\outputs\flutter-apk\app-development-debug.apk -Algorithm SHA256

# Install on target emulator
adb -s <verified-serial> install -r D:\abashyaka-hub\apps\mobile\build\app\outputs\flutter-apk\app-development-debug.apk

# Launch app
adb -s <verified-serial> shell monkey -p com.abashyaka.app.dev -c android.intent.category.LAUNCHER 1
```
