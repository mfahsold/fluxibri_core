# ♟️ Visual Chess Opener Trainer

An interactive, cross-platform chess opening trainer with 3D visualization, gamification, and comprehensive opening guidance.

## 🌟 Features

### Interactive Opening Trainer
- **Real-time chess board** with tap-to-select, tap-to-move interface
- **Opening database** with comprehensive coverage of popular openings (e4, d4, Sicilian, Ruy Lopez, Queen's Gambit, etc.)
- **Pros & Cons analysis** for each opening variation
- **Move suggestions** based on opening theory
- **Instant feedback** on moves with points and streaks

### Visual Opening Tree
- **Interactive tree** showing opening variations and branches
- **Expandable/collapsible nodes** for exploring different decision paths
- **Tap controls** to expand branches and view details
- **Color-coded levels** for easy navigation

### Gamification System
- **Points & Levels**: Earn points for correct moves, level up every 100 points
- **Streak system**: Build streaks for bonus points
- **Achievements**: 6 different achievements to unlock
- **Progress tracking**: Track openings learned and games played

### Player Profile & Community Features
- **Customizable profile** with editable player name
- **Statistics dashboard**: Total points, openings learned, games played
- **Achievement showcase**: View unlocked and locked achievements
- **Progress indicators**: Visual progress bars and level badges

## 🚀 Cross-Platform Support

Built with **Expo (React Native)**, supporting:
- ✅ **Web** - Run in any modern browser
- ✅ **iOS** - Native iOS app (iPhone & iPad)
- ✅ **Android** - Native Android app

Single codebase for all platforms!

## 🛠️ Technology Stack

- **Framework**: Expo / React Native
- **Chess Logic**: chess.js (official chess library)
- **Chess UI**: Custom ChessBoard component
- **State Management**: Zustand
- **Navigation**: React Navigation
- **Styling**: React Native StyleSheet with LinearGradient

## 📦 Installation

### Prerequisites
- Node.js (v16 or higher)
- npm or yarn

### Setup

1. **Clone the repository**
   ```bash
   git clone https://github.com/mfahsold/visual_chess_opener.git
   cd visual_chess_opener
   ```

2. **Install dependencies**
   ```bash
   npm install
   ```

3. **Start the development server**
   ```bash
   npm start
   ```

   This will start the Expo development server with options to:
   - Press `w` to open in web browser
   - Press `a` to open in Android emulator (requires Android Studio)
   - Press `i` to open in iOS simulator (requires Xcode, macOS only)
   - Scan QR code with Expo Go app on your mobile device

## 📱 Running on Different Platforms

### Web (Easiest - No Setup Required!)
```bash
npm run web
```
Opens automatically in your default browser at `http://localhost:19006`

### Mobile Device (Easiest for Testing on Real Devices)
1. Install Expo Go app:
   - iOS: [App Store](https://apps.apple.com/app/expo-go/id982107779)
   - Android: [Google Play](https://play.google.com/store/apps/details?id=host.exp.exponent)
2. Run `npm start`
3. Scan QR code with your device

### Android Emulator
```bash
npm run android
```
*Requires Android Studio and Android SDK*

### iOS Simulator
```bash
npm run ios
```
*Requires Xcode (macOS only)*

## 🎯 Quick Testing Guide

See [TESTING.md](TESTING.md) for comprehensive testing instructions.

**Quick Test:**
1. Run `npm run web`
2. Navigate through the app:
   - Home → Opening Trainer
   - Make a move (tap "e4" suggestion)
   - View opening information
   - Explore the Opening Tree
   - Check your Profile

## 🏗️ Building for Production

### Web Build
```bash
npm run build:web
```

### Android Build
```bash
npm run build:android
```
*Requires EAS Build configured*

### iOS Build
```bash
npm run build:ios
```
*Requires EAS Build configured and Apple Developer account*

## 📚 Opening Database

The trainer includes comprehensive coverage of major chess openings:

### White Openings
- **e4 (King's Pawn)**: Ruy Lopez, Italian Game, Scotch Game, vs Sicilian, French, Caro-Kann
- **d4 (Queen's Pawn)**: Queen's Gambit (Accepted/Declined), Slav Defense, Indian Systems
- **Nf3 (Réti Opening)**: Flexible hypermodern system
- **c4 (English Opening)**: Strategic queenside play

### Black Defenses
- **e5**: Classical defense
- **Sicilian Defense**: Sharp counterattacking play
- **French Defense**: Solid positional defense
- **Caro-Kann**: Solid structure preservation
- **Indian Defenses**: King's Indian, Nimzo-Indian, Queen's Indian

Each opening includes:
- ECO code classification
- Detailed description
- Pros and cons analysis
- Popularity rating
- Difficulty level
- Variations and continuations

## 🎮 How to Play

1. **Start a new game** from the home screen
2. **Choose the Opening Trainer** mode
3. **Make moves** on the board by dragging pieces
4. **Follow opening theory** or use suggested moves
5. **Learn from feedback** showing pros/cons of each opening
6. **Earn points** for correct moves and build your streak
7. **Unlock achievements** by reaching milestones
8. **Explore variations** in the 3D tree visualization

## 🎯 Gamification Features

### Points System
- Correct opening move: **10 points**
- Using suggested move: **5 points**
- Streak bonus (5+ moves): **10 points**
- Complete opening: **50 bonus points**

### Achievements
1. **First Steps** - Learn your first opening (10 pts)
2. **Opening Explorer** - Learn 5 different openings (50 pts)
3. **Opening Master** - Learn 10 different openings (100 pts)
4. **Perfect Play** - Get 5 moves correct in a row (30 pts)
5. **Century Club** - Score 100 total points (20 pts)
6. **Daily Dedication** - Practice every day for a week (50 pts)

## 🗺️ Roadmap

### Current Version (1.0.0)
- ✅ Interactive chess board
- ✅ Opening database with analysis
- ✅ Gamification system
- ✅ Player profiles
- ✅ 3D tree visualization
- ✅ Cross-platform support (Web, iOS, Android)

### Future Plans
- [ ] Multiplayer mode
- [ ] Online leaderboards
- [ ] Opening quizzes
- [ ] Spaced repetition training
- [ ] Import PGN games
- [ ] Custom opening creation
- [ ] Social sharing features
- [ ] Video tutorials integration
- [ ] Advanced statistics
- [ ] Dark mode

## 🤝 Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

## 📄 License

MIT License - see LICENSE file for details

## 🙏 Acknowledgments

- **chess.js** - Chess logic engine
- **react-native-chessboard** - Beautiful chess board component
- **Three.js** - 3D graphics library
- **Expo** - Cross-platform development framework
- Chess opening theory from various sources and ECO classification

## 📧 Contact

For questions or suggestions, please open an issue on GitHub.

---

**Built with ♟️ and ❤️ for chess enthusiasts everywhere**
