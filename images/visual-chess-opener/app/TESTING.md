# Testing Guide for Visual Chess Opener Trainer

## Quick Start

### Web Testing (Easiest)
```bash
npm start -- --web
```
Or simply:
```bash
npm run web
```

This will start the development server and open the app in your default browser.

### iOS Testing (macOS only)
```bash
npm run ios
```
Requires Xcode to be installed.

### Android Testing
```bash
npm run android
```
Requires Android Studio and Android SDK to be installed.

### Mobile Device Testing (Easiest for mobile)
1. Install Expo Go app on your device:
   - iOS: https://apps.apple.com/app/expo-go/id982107779
   - Android: https://play.google.com/store/apps/details?id=host.exp.exponent

2. Start the development server:
   ```bash
   npm start
   ```

3. Scan the QR code with:
   - iOS: Camera app
   - Android: Expo Go app

## Features to Test

### Home Screen
- [ ] View player statistics (points, openings learned, games played)
- [ ] Navigate to Opening Trainer
- [ ] Navigate to 3D Opening Tree
- [ ] Navigate to Player Profile

### Opening Trainer
- [ ] See chess board with starting position
- [ ] View suggested moves
- [ ] Make moves by tapping pieces and squares
- [ ] Earn points for correct moves (10 points per move)
- [ ] Build streak counter
- [ ] View opening information (name, description, pros/cons)
- [ ] Use suggested move buttons (5 points per suggested move)
- [ ] Complete an opening for bonus points
- [ ] Reset game

### Opening Tree Visualization
- [ ] View tree structure of openings
- [ ] Tap to expand/collapse branches
- [ ] Tap opening to view details
- [ ] See opening information panel
- [ ] Navigate through different depth levels

### Player Profile
- [ ] View current level and XP progress
- [ ] Edit player name
- [ ] View statistics grid
- [ ] See unlocked achievements
- [ ] See locked achievements with requirements

## Test Scenarios

### Scenario 1: Learn a New Opening
1. Start from Home Screen
2. Go to Opening Trainer
3. Tap a suggested move (e.g., "e4")
4. Verify points are awarded
5. See opening information displayed
6. Continue with more moves
7. Complete the opening line

Expected:
- Points increase with each move
- Streak counter increases
- Opening info updates
- Achievement "First Steps" unlocks after first opening

### Scenario 2: Build a Streak
1. Open Trainer
2. Make 5 correct moves in a row using suggested moves
3. Verify streak counter shows 5
4. Verify bonus points are awarded
5. Make an incorrect move
6. Verify streak resets

Expected:
- Streak counter increments
- Bonus points at streak = 5
- Achievement "Perfect Play" may unlock

### Scenario 3: Explore Opening Tree
1. Go to Opening Tree
2. Tap on "e4" opening
3. Expand to see variations
4. Tap on "Sicilian Defense"
5. View details panel
6. Close details
7. Explore other branches

Expected:
- Tree expands/collapses smoothly
- Details panel shows correct information
- Color coding helps distinguish levels

### Scenario 4: Profile Management
1. Go to Profile
2. Tap player name
3. Edit to new name
4. Save changes
5. Verify statistics are displayed
6. Check achievements section

Expected:
- Name updates correctly
- Stats reflect actual gameplay
- Achievements show locked/unlocked state

## Known Limitations

1. **Chess piece graphics**: Uses Unicode chess symbols, which may render differently on different devices
2. **3D visualization**: Simplified to 2D tree for compatibility across all platforms
3. **Drag-and-drop**: Uses tap-to-select, tap-to-move instead of true drag-and-drop
4. **Offline only**: No network features yet (planned for future)

## Performance Expectations

- **Load time**: 2-5 seconds on web, 5-10 seconds on mobile
- **Smooth animations**: 60 FPS on modern devices
- **Memory usage**: < 100MB on mobile
- **Battery impact**: Minimal (no background processes)

## Troubleshooting

### "Unable to resolve module"
```bash
npm install
# or
rm -rf node_modules package-lock.json && npm install
```

### Metro bundler issues
```bash
npx expo start --clear
```

### Web not working
```bash
npm install @expo/metro-runtime
npx expo start --web
```

### iOS/Android build failures
- Ensure Xcode (iOS) or Android Studio (Android) is properly installed
- Check that all required SDKs are installed
- Try running `npx expo doctor` to diagnose issues

## Reporting Issues

If you find bugs or have suggestions:
1. Check existing issues on GitHub
2. Create a new issue with:
   - Description of the problem
   - Steps to reproduce
   - Expected vs actual behavior
   - Screenshots if applicable
   - Platform and OS version

## Next Steps for Testing

After manual testing, consider:
1. Writing automated tests with Jest
2. E2E testing with Detox
3. Performance profiling with React Native Performance
4. Accessibility testing
5. Cross-device compatibility testing
