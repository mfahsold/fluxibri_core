import { create } from 'zustand';

export const useGameStore = create((set, get) => ({
  // Player profile
  playerProfile: {
    name: 'Guest Player',
    level: 1,
    totalPoints: 0,
    openingsLearned: 0,
    gamesPlayed: 0,
    achievements: []
  },

  // Current game state
  currentOpening: null,
  moveHistory: [],
  score: 0,
  streak: 0,

  // Gamification
  achievements: [
    { id: 'first_opening', name: 'First Steps', description: 'Learn your first opening', points: 10, unlocked: false },
    { id: 'five_openings', name: 'Opening Explorer', description: 'Learn 5 different openings', points: 50, unlocked: false },
    { id: 'ten_openings', name: 'Opening Master', description: 'Learn 10 different openings', points: 100, unlocked: false },
    { id: 'perfect_streak', name: 'Perfect Play', description: 'Get 5 moves correct in a row', points: 30, unlocked: false },
    { id: 'century', name: 'Century Club', description: 'Score 100 total points', points: 20, unlocked: false },
    { id: 'daily_practice', name: 'Daily Dedication', description: 'Practice every day for a week', points: 50, unlocked: false }
  ],

  // Actions
  updatePlayerName: (name) => set((state) => ({
    playerProfile: { ...state.playerProfile, name }
  })),

  addPoints: (points) => set((state) => {
    const newPoints = state.playerProfile.totalPoints + points;
    const newLevel = Math.floor(newPoints / 100) + 1;
    
    return {
      playerProfile: {
        ...state.playerProfile,
        totalPoints: newPoints,
        level: newLevel
      },
      score: state.score + points
    };
  }),

  incrementStreak: () => set((state) => {
    const newStreak = state.streak + 1;
    const bonusPoints = newStreak >= 5 ? 10 : 0;
    
    if (bonusPoints > 0) {
      return {
        streak: newStreak,
        score: state.score + bonusPoints,
        playerProfile: {
          ...state.playerProfile,
          totalPoints: state.playerProfile.totalPoints + bonusPoints
        }
      };
    }
    
    return { streak: newStreak };
  }),

  resetStreak: () => set({ streak: 0 }),

  setCurrentOpening: (opening) => set({ currentOpening: opening }),

  addMoveToHistory: (move) => set((state) => ({
    moveHistory: [...state.moveHistory, move]
  })),

  clearMoveHistory: () => set({ moveHistory: [] }),

  unlockAchievement: (achievementId) => set((state) => {
    const achievement = state.achievements.find(a => a.id === achievementId);
    if (!achievement || achievement.unlocked) return state;

    const updatedAchievements = state.achievements.map(a =>
      a.id === achievementId ? { ...a, unlocked: true } : a
    );

    const updatedProfile = {
      ...state.playerProfile,
      totalPoints: state.playerProfile.totalPoints + achievement.points,
      achievements: [...state.playerProfile.achievements, achievementId]
    };

    return {
      achievements: updatedAchievements,
      playerProfile: updatedProfile
    };
  }),

  incrementOpeningsLearned: () => {
    const { unlockAchievement } = get();
    
    return set((state) => {
      const newCount = state.playerProfile.openingsLearned + 1;
      
      // Check for achievement unlocks
      if (newCount === 1) unlockAchievement('first_opening');
      if (newCount === 5) unlockAchievement('five_openings');
      if (newCount === 10) unlockAchievement('ten_openings');
      
      return {
        playerProfile: {
          ...state.playerProfile,
          openingsLearned: newCount
        }
      };
    });
  },

  incrementGamesPlayed: () => set((state) => ({
    playerProfile: {
      ...state.playerProfile,
      gamesPlayed: state.playerProfile.gamesPlayed + 1
    }
  })),

  resetGame: () => set({
    currentOpening: null,
    moveHistory: [],
    score: 0,
    streak: 0
  })
}));
