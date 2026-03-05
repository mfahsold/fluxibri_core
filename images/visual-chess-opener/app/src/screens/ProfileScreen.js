import React from 'react';
import {
  View,
  Text,
  StyleSheet,
  ScrollView,
  TouchableOpacity,
  TextInput,
} from 'react-native';
import { LinearGradient } from 'expo-linear-gradient';
import { useGameStore } from '../store/gameStore';

export default function ProfileScreen() {
  const {
    playerProfile,
    achievements,
    updatePlayerName,
  } = useGameStore();

  const [editingName, setEditingName] = React.useState(false);
  const [newName, setNewName] = React.useState(playerProfile.name);

  const handleSaveName = () => {
    if (newName.trim()) {
      updatePlayerName(newName.trim());
      setEditingName(false);
    }
  };

  const unlockedAchievements = achievements.filter(a => a.unlocked);
  const lockedAchievements = achievements.filter(a => !a.unlocked);

  return (
    <ScrollView style={styles.container} contentContainerStyle={styles.content}>
      <LinearGradient
        colors={['#667eea', '#764ba2']}
        style={styles.profileHeader}
      >
        {editingName ? (
          <View style={styles.nameEdit}>
            <TextInput
              style={styles.nameInput}
              value={newName}
              onChangeText={setNewName}
              placeholder="Enter your name"
              placeholderTextColor="#ccc"
            />
            <TouchableOpacity style={styles.saveButton} onPress={handleSaveName}>
              <Text style={styles.saveButtonText}>Save</Text>
            </TouchableOpacity>
          </View>
        ) : (
          <TouchableOpacity onPress={() => setEditingName(true)}>
            <Text style={styles.playerName}>{playerProfile.name}</Text>
            <Text style={styles.editHint}>Tap to edit</Text>
          </TouchableOpacity>
        )}
        
        <View style={styles.levelBadge}>
          <Text style={styles.levelText}>Level {playerProfile.level}</Text>
        </View>
        
        <View style={styles.progressContainer}>
          <Text style={styles.progressText}>
            {playerProfile.totalPoints % 100} / 100 XP to next level
          </Text>
          <View style={styles.progressBar}>
            <View 
              style={[
                styles.progressFill, 
                { width: `${(playerProfile.totalPoints % 100)}%` }
              ]} 
            />
          </View>
        </View>
      </LinearGradient>

      <View style={styles.statsGrid}>
        <View style={styles.statCard}>
          <Text style={styles.statValue}>{playerProfile.totalPoints}</Text>
          <Text style={styles.statLabel}>Total Points</Text>
        </View>
        <View style={styles.statCard}>
          <Text style={styles.statValue}>{playerProfile.openingsLearned}</Text>
          <Text style={styles.statLabel}>Openings Learned</Text>
        </View>
        <View style={styles.statCard}>
          <Text style={styles.statValue}>{playerProfile.gamesPlayed}</Text>
          <Text style={styles.statLabel}>Games Played</Text>
        </View>
        <View style={styles.statCard}>
          <Text style={styles.statValue}>{unlockedAchievements.length}</Text>
          <Text style={styles.statLabel}>Achievements</Text>
        </View>
      </View>

      <View style={styles.section}>
        <Text style={styles.sectionTitle}>🏆 Achievements</Text>
        
        {unlockedAchievements.length > 0 && (
          <>
            <Text style={styles.subTitle}>Unlocked</Text>
            {unlockedAchievements.map((achievement) => (
              <View key={achievement.id} style={[styles.achievementCard, styles.unlockedCard]}>
                <View style={styles.achievementHeader}>
                  <Text style={styles.achievementName}>{achievement.name}</Text>
                  <View style={styles.pointsBadge}>
                    <Text style={styles.pointsText}>+{achievement.points}</Text>
                  </View>
                </View>
                <Text style={styles.achievementDescription}>{achievement.description}</Text>
              </View>
            ))}
          </>
        )}

        {lockedAchievements.length > 0 && (
          <>
            <Text style={styles.subTitle}>Locked</Text>
            {lockedAchievements.map((achievement) => (
              <View key={achievement.id} style={[styles.achievementCard, styles.lockedCard]}>
                <View style={styles.achievementHeader}>
                  <Text style={styles.achievementNameLocked}>🔒 {achievement.name}</Text>
                  <View style={[styles.pointsBadge, styles.pointsBadgeLocked]}>
                    <Text style={styles.pointsText}>+{achievement.points}</Text>
                  </View>
                </View>
                <Text style={styles.achievementDescriptionLocked}>{achievement.description}</Text>
              </View>
            ))}
          </>
        )}
      </View>
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  container: {
    flex: 1,
    backgroundColor: '#f5f5f5',
  },
  content: {
    paddingBottom: 40,
  },
  profileHeader: {
    padding: 30,
    alignItems: 'center',
    marginBottom: 20,
  },
  playerName: {
    fontSize: 28,
    fontWeight: 'bold',
    color: 'white',
    textAlign: 'center',
  },
  editHint: {
    fontSize: 12,
    color: 'white',
    opacity: 0.7,
    textAlign: 'center',
    marginTop: 5,
  },
  nameEdit: {
    width: '100%',
    alignItems: 'center',
  },
  nameInput: {
    backgroundColor: 'white',
    borderRadius: 10,
    padding: 12,
    fontSize: 18,
    width: '80%',
    marginBottom: 10,
    textAlign: 'center',
  },
  saveButton: {
    backgroundColor: '#4CAF50',
    borderRadius: 8,
    paddingHorizontal: 20,
    paddingVertical: 10,
  },
  saveButtonText: {
    color: 'white',
    fontWeight: 'bold',
    fontSize: 16,
  },
  levelBadge: {
    backgroundColor: 'rgba(255, 255, 255, 0.3)',
    borderRadius: 20,
    paddingHorizontal: 20,
    paddingVertical: 8,
    marginTop: 15,
  },
  levelText: {
    fontSize: 18,
    fontWeight: 'bold',
    color: 'white',
  },
  progressContainer: {
    width: '100%',
    marginTop: 15,
  },
  progressText: {
    fontSize: 14,
    color: 'white',
    textAlign: 'center',
    marginBottom: 8,
  },
  progressBar: {
    width: '100%',
    height: 10,
    backgroundColor: 'rgba(255, 255, 255, 0.3)',
    borderRadius: 5,
    overflow: 'hidden',
  },
  progressFill: {
    height: '100%',
    backgroundColor: '#4CAF50',
  },
  statsGrid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    padding: 15,
    justifyContent: 'space-between',
  },
  statCard: {
    backgroundColor: 'white',
    borderRadius: 12,
    padding: 20,
    width: '48%',
    marginBottom: 15,
    alignItems: 'center',
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 2 },
    shadowOpacity: 0.1,
    shadowRadius: 4,
    elevation: 3,
  },
  statValue: {
    fontSize: 32,
    fontWeight: 'bold',
    color: '#667eea',
    marginBottom: 5,
  },
  statLabel: {
    fontSize: 12,
    color: '#666',
    textAlign: 'center',
  },
  section: {
    padding: 15,
  },
  sectionTitle: {
    fontSize: 24,
    fontWeight: 'bold',
    color: '#333',
    marginBottom: 15,
  },
  subTitle: {
    fontSize: 18,
    fontWeight: '600',
    color: '#666',
    marginTop: 10,
    marginBottom: 10,
  },
  achievementCard: {
    borderRadius: 12,
    padding: 15,
    marginBottom: 12,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 2 },
    shadowOpacity: 0.1,
    shadowRadius: 4,
    elevation: 3,
  },
  unlockedCard: {
    backgroundColor: '#4CAF50',
  },
  lockedCard: {
    backgroundColor: 'white',
  },
  achievementHeader: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    marginBottom: 5,
  },
  achievementName: {
    fontSize: 16,
    fontWeight: 'bold',
    color: 'white',
    flex: 1,
  },
  achievementNameLocked: {
    fontSize: 16,
    fontWeight: 'bold',
    color: '#999',
    flex: 1,
  },
  achievementDescription: {
    fontSize: 14,
    color: 'white',
    opacity: 0.9,
  },
  achievementDescriptionLocked: {
    fontSize: 14,
    color: '#999',
  },
  pointsBadge: {
    backgroundColor: 'rgba(255, 255, 255, 0.3)',
    borderRadius: 12,
    paddingHorizontal: 10,
    paddingVertical: 4,
  },
  pointsBadgeLocked: {
    backgroundColor: '#f0f0f0',
  },
  pointsText: {
    fontSize: 12,
    fontWeight: 'bold',
    color: 'white',
  },
});
