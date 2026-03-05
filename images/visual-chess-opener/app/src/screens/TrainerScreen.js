import React, { useState, useEffect } from 'react';
import {
  View,
  Text,
  StyleSheet,
  ScrollView,
  TouchableOpacity,
  Alert,
  Dimensions,
} from 'react-native';
import { Chess } from 'chess.js';
import ChessBoard from '../components/ChessBoard';
import { useGameStore } from '../store/gameStore';
import { chessOpenings, getAvailableMoves } from '../data/openings';

const { width } = Dimensions.get('window');

export default function TrainerScreen() {
  const [game] = useState(new Chess());
  const [fen, setFen] = useState(game.fen());
  const [currentPath, setCurrentPath] = useState([]);
  const [selectedOpening, setSelectedOpening] = useState(null);
  const [availableMoves, setAvailableMoves] = useState([]);
  
  const {
    addPoints,
    incrementStreak,
    resetStreak,
    incrementOpeningsLearned,
    incrementGamesPlayed,
    streak,
    score,
  } = useGameStore();

  useEffect(() => {
    // Initialize with available first moves
    const firstMoves = Object.keys(chessOpenings).map(move => ({
      move,
      data: chessOpenings[move]
    }));
    setAvailableMoves(firstMoves);
  }, []);

  const handleMove = (from, to) => {
    try {
      const move = game.move({ from, to, promotion: 'q' });
      
      if (move) {
        const moveNotation = move.san;
        setFen(game.fen());
        
        // Check if this is a valid opening move
        const expectedMoves = getAvailableMoves(currentPath);
        const matchingMove = expectedMoves.find(m => 
          m.move === moveNotation || m.move === move.from + move.to
        );
        
        if (matchingMove) {
          // Correct move!
          addPoints(10);
          incrementStreak();
          
          const newPath = [...currentPath, { move: moveNotation, data: matchingMove.data }];
          setCurrentPath(newPath);
          setSelectedOpening(matchingMove.data);
          
          // Update available next moves
          const nextMoves = getAvailableMoves(newPath);
          setAvailableMoves(nextMoves);
          
          if (currentPath.length === 0) {
            incrementOpeningsLearned();
          }
          
          if (nextMoves.length === 0) {
            Alert.alert(
              'Opening Complete! 🎉',
              `You've completed the ${matchingMove.data.name}! +50 bonus points`,
              [{ text: 'New Game', onPress: resetGame }]
            );
            addPoints(50);
          }
        } else {
          // Incorrect move
          resetStreak();
          Alert.alert(
            'Not in opening theory',
            'This move is not part of the current opening line. Try one of the suggested moves.',
            [{ text: 'OK' }]
          );
          game.undo();
          setFen(game.fen());
        }
      }
    } catch (error) {
      // Invalid move
    }
  };

  const resetGame = () => {
    game.reset();
    setFen(game.fen());
    setCurrentPath([]);
    setSelectedOpening(null);
    const firstMoves = Object.keys(chessOpenings).map(move => ({
      move,
      data: chessOpenings[move]
    }));
    setAvailableMoves(firstMoves);
    incrementGamesPlayed();
  };

  const handleSuggestedMove = (suggestedMove) => {
    try {
      const move = game.move(suggestedMove.move);
      if (move) {
        setFen(game.fen());
        addPoints(5);
        incrementStreak();
        
        const newPath = [...currentPath, { move: suggestedMove.move, data: suggestedMove.data }];
        setCurrentPath(newPath);
        setSelectedOpening(suggestedMove.data);
        
        const nextMoves = getAvailableMoves(newPath);
        setAvailableMoves(nextMoves);
        
        if (currentPath.length === 0) {
          incrementOpeningsLearned();
        }
      }
    } catch (error) {
      console.error('Move error:', error);
    }
  };

  return (
    <ScrollView style={styles.container} contentContainerStyle={styles.content}>
      <View style={styles.scoreContainer}>
        <View style={styles.scoreCard}>
          <Text style={styles.scoreLabel}>Score</Text>
          <Text style={styles.scoreValue}>{score}</Text>
        </View>
        <View style={styles.scoreCard}>
          <Text style={styles.scoreLabel}>Streak</Text>
          <Text style={styles.scoreValue}>🔥 {streak}</Text>
        </View>
      </View>

      <View style={styles.boardContainer}>
        <ChessBoard
          fen={fen}
          onMove={handleMove}
        />
      </View>

      {selectedOpening && (
        <View style={styles.openingInfo}>
          <Text style={styles.openingName}>{selectedOpening.name}</Text>
          {selectedOpening.eco && (
            <Text style={styles.openingEco}>ECO: {selectedOpening.eco}</Text>
          )}
          <Text style={styles.openingDescription}>{selectedOpening.description}</Text>
          
          {selectedOpening.pros && selectedOpening.pros.length > 0 && (
            <View style={styles.section}>
              <Text style={styles.sectionTitle}>✅ Pros:</Text>
              {selectedOpening.pros.map((pro, idx) => (
                <Text key={idx} style={styles.listItem}>• {pro}</Text>
              ))}
            </View>
          )}
          
          {selectedOpening.cons && selectedOpening.cons.length > 0 && (
            <View style={styles.section}>
              <Text style={styles.sectionTitle}>⚠️ Cons:</Text>
              {selectedOpening.cons.map((con, idx) => (
                <Text key={idx} style={styles.listItem}>• {con}</Text>
              ))}
            </View>
          )}
        </View>
      )}

      {availableMoves.length > 0 && (
        <View style={styles.suggestionsContainer}>
          <Text style={styles.suggestionsTitle}>Suggested Moves:</Text>
          <ScrollView horizontal showsHorizontalScrollIndicator={false}>
            {availableMoves.map((moveObj, idx) => (
              <TouchableOpacity
                key={idx}
                style={styles.suggestionButton}
                onPress={() => handleSuggestedMove(moveObj)}
              >
                <Text style={styles.suggestionMove}>{moveObj.move}</Text>
                <Text style={styles.suggestionName}>{moveObj.data.name}</Text>
              </TouchableOpacity>
            ))}
          </ScrollView>
        </View>
      )}

      <TouchableOpacity style={styles.resetButton} onPress={resetGame}>
        <Text style={styles.resetButtonText}>New Game</Text>
      </TouchableOpacity>
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  container: {
    flex: 1,
    backgroundColor: '#f5f5f5',
  },
  content: {
    padding: 20,
    paddingBottom: 40,
  },
  scoreContainer: {
    flexDirection: 'row',
    justifyContent: 'space-around',
    marginBottom: 20,
  },
  scoreCard: {
    backgroundColor: 'white',
    borderRadius: 12,
    padding: 15,
    alignItems: 'center',
    minWidth: 120,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 2 },
    shadowOpacity: 0.1,
    shadowRadius: 4,
    elevation: 3,
  },
  scoreLabel: {
    fontSize: 14,
    color: '#666',
    marginBottom: 5,
  },
  scoreValue: {
    fontSize: 24,
    fontWeight: 'bold',
    color: '#667eea',
  },
  boardContainer: {
    alignItems: 'center',
    marginBottom: 20,
    backgroundColor: 'white',
    borderRadius: 12,
    padding: 10,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 4 },
    shadowOpacity: 0.2,
    shadowRadius: 8,
    elevation: 5,
  },
  openingInfo: {
    backgroundColor: 'white',
    borderRadius: 12,
    padding: 20,
    marginBottom: 20,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 2 },
    shadowOpacity: 0.1,
    shadowRadius: 4,
    elevation: 3,
  },
  openingName: {
    fontSize: 22,
    fontWeight: 'bold',
    color: '#333',
    marginBottom: 5,
  },
  openingEco: {
    fontSize: 14,
    color: '#667eea',
    marginBottom: 10,
  },
  openingDescription: {
    fontSize: 16,
    color: '#666',
    marginBottom: 15,
    lineHeight: 22,
  },
  section: {
    marginTop: 15,
  },
  sectionTitle: {
    fontSize: 16,
    fontWeight: 'bold',
    color: '#333',
    marginBottom: 8,
  },
  listItem: {
    fontSize: 14,
    color: '#666',
    marginLeft: 10,
    marginBottom: 5,
    lineHeight: 20,
  },
  suggestionsContainer: {
    marginBottom: 20,
  },
  suggestionsTitle: {
    fontSize: 18,
    fontWeight: 'bold',
    color: '#333',
    marginBottom: 12,
  },
  suggestionButton: {
    backgroundColor: '#667eea',
    borderRadius: 10,
    padding: 15,
    marginRight: 10,
    minWidth: 120,
    alignItems: 'center',
  },
  suggestionMove: {
    fontSize: 18,
    fontWeight: 'bold',
    color: 'white',
    marginBottom: 5,
  },
  suggestionName: {
    fontSize: 12,
    color: 'white',
    opacity: 0.9,
    textAlign: 'center',
  },
  resetButton: {
    backgroundColor: '#764ba2',
    borderRadius: 10,
    padding: 15,
    alignItems: 'center',
  },
  resetButtonText: {
    fontSize: 18,
    fontWeight: 'bold',
    color: 'white',
  },
});

