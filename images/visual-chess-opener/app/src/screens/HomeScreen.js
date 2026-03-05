import React from 'react';
import {
  View,
  Text,
  TouchableOpacity,
  StyleSheet,
  ScrollView,
  Dimensions,
} from 'react-native';
import { LinearGradient } from 'expo-linear-gradient';
import { useGameStore } from '../store/gameStore';

const { width } = Dimensions.get('window');

export default function HomeScreen({ navigation }) {
  const playerProfile = useGameStore(state => state.playerProfile);

  return (
    <LinearGradient
      colors={['#667eea', '#764ba2']}
      style={styles.container}
    >
      <ScrollView contentContainerStyle={styles.scrollContent}>
        <View style={styles.header}>
          <Text style={styles.title}>Welcome, {playerProfile.name}!</Text>
          <Text style={styles.subtitle}>Level {playerProfile.level}</Text>
        </View>

        <View style={styles.statsContainer}>
          <View style={styles.statCard}>
            <Text style={styles.statNumber}>{playerProfile.totalPoints}</Text>
            <Text style={styles.statLabel}>Total Points</Text>
          </View>
          <View style={styles.statCard}>
            <Text style={styles.statNumber}>{playerProfile.openingsLearned}</Text>
            <Text style={styles.statLabel}>Openings Learned</Text>
          </View>
          <View style={styles.statCard}>
            <Text style={styles.statNumber}>{playerProfile.gamesPlayed}</Text>
            <Text style={styles.statLabel}>Games Played</Text>
          </View>
        </View>

        <View style={styles.menuContainer}>
          <TouchableOpacity
            style={styles.menuButton}
            onPress={() => navigation.navigate('Trainer')}
          >
            <Text style={styles.menuButtonIcon}>🎮</Text>
            <Text style={styles.menuButtonTitle}>Opening Trainer</Text>
            <Text style={styles.menuButtonSubtitle}>
              Practice and learn chess openings interactively
            </Text>
          </TouchableOpacity>

          <TouchableOpacity
            style={styles.menuButton}
            onPress={() => navigation.navigate('Tree3D')}
          >
            <Text style={styles.menuButtonIcon}>🌳</Text>
            <Text style={styles.menuButtonTitle}>3D Opening Tree</Text>
            <Text style={styles.menuButtonSubtitle}>
              Explore openings in 3D visualization
            </Text>
          </TouchableOpacity>

          <TouchableOpacity
            style={styles.menuButton}
            onPress={() => navigation.navigate('Profile')}
          >
            <Text style={styles.menuButtonIcon}>👤</Text>
            <Text style={styles.menuButtonTitle}>Player Profile</Text>
            <Text style={styles.menuButtonSubtitle}>
              View your stats and achievements
            </Text>
          </TouchableOpacity>
        </View>

        <View style={styles.footer}>
          <Text style={styles.footerText}>
            Master chess openings with visual guidance
          </Text>
          <Text style={styles.footerSubtext}>
            Cross-platform: Web • iOS • Android
          </Text>
        </View>
      </ScrollView>
    </LinearGradient>
  );
}

const styles = StyleSheet.create({
  container: {
    flex: 1,
  },
  scrollContent: {
    padding: 20,
    paddingBottom: 40,
  },
  header: {
    alignItems: 'center',
    marginBottom: 30,
  },
  title: {
    fontSize: 28,
    fontWeight: 'bold',
    color: 'white',
    textAlign: 'center',
    marginBottom: 5,
  },
  subtitle: {
    fontSize: 18,
    color: 'white',
    opacity: 0.9,
  },
  statsContainer: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    marginBottom: 30,
  },
  statCard: {
    backgroundColor: 'rgba(255, 255, 255, 0.2)',
    borderRadius: 12,
    padding: 15,
    flex: 1,
    marginHorizontal: 5,
    alignItems: 'center',
  },
  statNumber: {
    fontSize: 28,
    fontWeight: 'bold',
    color: 'white',
    marginBottom: 5,
  },
  statLabel: {
    fontSize: 12,
    color: 'white',
    opacity: 0.9,
    textAlign: 'center',
  },
  menuContainer: {
    marginBottom: 30,
  },
  menuButton: {
    backgroundColor: 'white',
    borderRadius: 12,
    padding: 20,
    marginBottom: 15,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 4 },
    shadowOpacity: 0.3,
    shadowRadius: 8,
    elevation: 8,
  },
  menuButtonIcon: {
    fontSize: 40,
    marginBottom: 10,
  },
  menuButtonTitle: {
    fontSize: 20,
    fontWeight: 'bold',
    color: '#333',
    marginBottom: 5,
  },
  menuButtonSubtitle: {
    fontSize: 14,
    color: '#666',
  },
  footer: {
    alignItems: 'center',
    marginTop: 20,
  },
  footerText: {
    fontSize: 16,
    color: 'white',
    opacity: 0.9,
    textAlign: 'center',
    marginBottom: 5,
  },
  footerSubtext: {
    fontSize: 12,
    color: 'white',
    opacity: 0.7,
    textAlign: 'center',
  },
});
