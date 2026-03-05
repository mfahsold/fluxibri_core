# Visual Chess Opener Trainer - Architecture

## Project Structure

```
visual_chess_opener/
├── App.js                 # Main app entry with navigation
├── app.json              # Expo configuration
├── package.json          # Dependencies and scripts
├── babel.config.js       # Babel configuration
├── assets/               # Images, icons, fonts
├── src/
│   ├── screens/          # Main app screens
│   │   ├── HomeScreen.js       # Landing page
│   │   ├── TrainerScreen.js    # Opening trainer
│   │   ├── Tree3DScreen.js     # 3D visualization
│   │   └── ProfileScreen.js    # User profile
│   ├── components/       # Reusable components
│   ├── data/
│   │   └── openings.js         # Chess opening database
│   ├── store/
│   │   └── gameStore.js        # Zustand state management
│   └── utils/            # Helper functions
```

## Key Technologies

### React Native + Expo
- **Cross-platform**: Single codebase for Web, iOS, Android
- **Fast development**: Hot reload, easy testing
- **Native components**: Better performance than web views

### Chess Logic
- **chess.js**: Validates moves, handles game state
- **Custom ChessBoard**: Cross-platform board component with tap interface
- Supports standard chess notation (SAN, FEN)

### Visualization
- **2D Tree View**: Interactive opening tree with expand/collapse
- **React Native components**: Native performance across platforms

### State Management
- **Zustand**: Lightweight, hooks-based
- No boilerplate compared to Redux
- Perfect for small to medium apps

### Navigation
- **React Navigation**: De facto standard for React Native
- Stack navigation for screen hierarchy
- Customizable headers and transitions

## Data Flow

1. **User makes move** on chessboard
2. **chess.js validates** the move
3. **gameStore checks** if move matches opening theory
4. **Points/achievements** updated via Zustand
5. **UI reflects** new state automatically
6. **Opening info** displayed based on current position

## State Structure

```javascript
{
  playerProfile: {
    name: string,
    level: number,
    totalPoints: number,
    openingsLearned: number,
    gamesPlayed: number,
    achievements: string[]
  },
  currentOpening: object | null,
  moveHistory: string[],
  score: number,
  streak: number,
  achievements: Achievement[]
}
```

## Opening Database Structure

Nested tree structure:
```javascript
{
  "move": {
    name: string,
    eco: string,
    description: string,
    pros: string[],
    cons: string[],
    popularity: number,
    difficulty: string,
    variations: { /* nested moves */ },
    nextMoves: { /* nested moves */ }
  }
}
```

## Platform-Specific Notes

### Web
- Runs in browser using React Native Web
- 3D visualization may have performance limitations
- Good for desktop practice

### iOS
- Native performance
- Full 3D capabilities
- Requires iOS 13+

### Android
- Native performance
- Full 3D capabilities
- Requires Android 5.0+

## Performance Considerations

- **Opening database**: Loaded once at startup
- **3D tree**: Limited depth to maintain 60fps
- **Chessboard**: Native component, optimized
- **State updates**: Batched for efficiency

## Future Architecture Plans

- **Backend API**: For multiplayer and leaderboards
- **Local storage**: Persist user progress
- **Analytics**: Track learning progress
- **Cloud sync**: Sync across devices
