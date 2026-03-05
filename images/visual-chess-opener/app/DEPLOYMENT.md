# Deployment Guide

## Overview

This guide covers deploying the Visual Chess Opener Trainer to Web, iOS, and Android platforms.

## Prerequisites

- EAS CLI installed: `npm install -g eas-cli`
- Expo account: Sign up at https://expo.dev
- Apple Developer account (for iOS)
- Google Play Developer account (for Android)

## Web Deployment

### Option 1: Static Export (Recommended)

1. Build the web version:
   ```bash
   npm run build:web
   ```

2. The output will be in `web-build/` directory

3. Deploy to hosting service:

   **Vercel:**
   ```bash
   npm install -g vercel
   vercel --prod
   ```

   **Netlify:**
   ```bash
   npm install -g netlify-cli
   netlify deploy --prod --dir=web-build
   ```

   **GitHub Pages:**
   ```bash
   npm install -g gh-pages
   gh-pages -d web-build
   ```

### Option 2: Expo Web Hosting

```bash
npx expo export:web
# Follow prompts to publish to Expo's hosting
```

## iOS Deployment

### Setup (First Time)

1. Log in to EAS:
   ```bash
   eas login
   ```

2. Configure the project:
   ```bash
   eas build:configure
   ```

3. Update `app.json` with your bundle identifier:
   ```json
   {
     "ios": {
       "bundleIdentifier": "com.yourcompany.visualchessopener"
     }
   }
   ```

### Build for App Store

1. Create a build:
   ```bash
   eas build --platform ios
   ```

2. Wait for build to complete (15-30 minutes)

3. Download the build or submit to App Store:
   ```bash
   eas submit --platform ios
   ```

### TestFlight Distribution

For beta testing:
```bash
eas build --platform ios --profile preview
```

Then upload to TestFlight through App Store Connect.

## Android Deployment

### Setup (First Time)

1. Update `app.json` with your package name:
   ```json
   {
     "android": {
       "package": "com.yourcompany.visualchessopener"
     }
   }
   ```

2. Generate a keystore (if you don't have one):
   ```bash
   eas credentials
   ```

### Build for Play Store

1. Create a production build:
   ```bash
   eas build --platform android --profile production
   ```

2. Wait for build to complete (15-30 minutes)

3. Download the APK or AAB

4. Submit to Google Play:
   ```bash
   eas submit --platform android
   ```

### APK for Direct Distribution

For testing or distribution outside Play Store:
```bash
eas build --platform android --profile preview
```

Download the APK and share directly.

## Environment Configuration

### Production Environment Variables

Create `.env.production`:
```bash
# API endpoints (when backend is added)
API_URL=https://api.yourserver.com

# Analytics
ANALYTICS_ID=your_analytics_id

# Feature flags
ENABLE_COMMUNITY=true
ENABLE_MULTIPLAYER=false
```

Update `app.json`:
```json
{
  "expo": {
    "extra": {
      "apiUrl": process.env.API_URL
    }
  }
}
```

## Build Profiles

Create `eas.json` for different build configurations:

```json
{
  "build": {
    "development": {
      "developmentClient": true,
      "distribution": "internal"
    },
    "preview": {
      "distribution": "internal",
      "ios": {
        "simulator": true
      }
    },
    "production": {
      "autoIncrement": true
    }
  },
  "submit": {
    "production": {
      "ios": {
        "appleId": "your-apple-id@example.com",
        "ascAppId": "1234567890"
      },
      "android": {
        "serviceAccountKeyPath": "./service-account-key.json",
        "track": "internal"
      }
    }
  }
}
```

## CI/CD Integration

### GitHub Actions

Create `.github/workflows/deploy.yml`:

```yaml
name: Deploy

on:
  push:
    branches: [main]

jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v2
      - uses: actions/setup-node@v2
        with:
          node-version: 16
      - run: npm install
      - run: npx expo-cli build:web
      # Add deployment steps
```

## Monitoring & Analytics

### Sentry for Error Tracking

1. Install Sentry:
   ```bash
   npm install sentry-expo
   ```

2. Initialize in `App.js`:
   ```javascript
   import * as Sentry from 'sentry-expo';
   
   Sentry.init({
     dsn: 'YOUR_SENTRY_DSN',
     enableInExpoDevelopment: true,
   });
   ```

### Google Analytics / Firebase

For usage analytics, integrate Firebase:
```bash
expo install firebase
```

## Version Management

Update version in `app.json` before each release:
```json
{
  "expo": {
    "version": "1.0.1",
    "ios": {
      "buildNumber": "2"
    },
    "android": {
      "versionCode": 2
    }
  }
}
```

## Checklist Before Release

- [ ] Update version numbers
- [ ] Test on physical devices (iOS & Android)
- [ ] Update screenshots for app stores
- [ ] Prepare app store descriptions
- [ ] Test all features work offline
- [ ] Check for console errors
- [ ] Verify analytics are working
- [ ] Test in-app purchases (if any)
- [ ] Review privacy policy
- [ ] Update changelog

## App Store Requirements

### iOS App Store

- [ ] App icons (required sizes)
- [ ] Launch screen
- [ ] Screenshots (all device sizes)
- [ ] App description
- [ ] Keywords
- [ ] Privacy policy URL
- [ ] Support URL

### Google Play Store

- [ ] Feature graphic (1024x500)
- [ ] App icon (512x512)
- [ ] Screenshots (min 2, max 8)
- [ ] Short description (80 chars)
- [ ] Full description (4000 chars)
- [ ] Privacy policy URL
- [ ] Content rating questionnaire

## Post-Deployment

1. Monitor crash reports
2. Check user reviews
3. Respond to feedback
4. Plan updates based on usage analytics
5. Maintain backward compatibility

## Rollback Procedure

If you need to rollback:

1. Revert to previous commit:
   ```bash
   git revert <commit-hash>
   ```

2. Build new version:
   ```bash
   eas build --platform all
   ```

3. Submit emergency update

## Support

- Expo Documentation: https://docs.expo.dev
- EAS Build: https://docs.expo.dev/build/introduction/
- EAS Submit: https://docs.expo.dev/submit/introduction/

## Future Enhancements

Once the web app is stable:
- [ ] Set up continuous deployment
- [ ] Add beta testing program
- [ ] Implement OTA updates with Expo Updates
- [ ] Add crash reporting and analytics
- [ ] Create automated testing pipeline
- [ ] Set up staging environment
