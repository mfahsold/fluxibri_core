import React from 'react';
import { View, Text, TouchableOpacity, StyleSheet, Dimensions } from 'react-native';

const { width } = Dimensions.get('window');
const BOARD_SIZE = Math.min(width - 40, 400);
const SQUARE_SIZE = BOARD_SIZE / 8;

// Chess piece Unicode symbols
const PIECES = {
  K: '♔', Q: '♕', R: '♖', B: '♗', N: '♘', P: '♙',
  k: '♚', q: '♛', r: '♜', b: '♝', n: '♞', p: '♟',
};

export default function ChessBoard({ fen, onMove }) {
  const [selectedSquare, setSelectedSquare] = React.useState(null);
  
  // Parse FEN to get board state
  const parseFen = (fen) => {
    const parts = fen.split(' ');
    const rows = parts[0].split('/');
    const board = [];
    
    rows.forEach(row => {
      const boardRow = [];
      for (let char of row) {
        if (isNaN(char)) {
          boardRow.push(char);
        } else {
          for (let i = 0; i < parseInt(char); i++) {
            boardRow.push(null);
          }
        }
      }
      board.push(boardRow);
    });
    
    return board;
  };
  
  const board = parseFen(fen);
  
  const handleSquarePress = (row, col) => {
    const from = selectedSquare;
    const to = String.fromCharCode(97 + col) + (8 - row);
    
    if (selectedSquare) {
      const fromSquare = selectedSquare;
      setSelectedSquare(null);
      
      if (onMove && fromSquare !== to) {
        onMove(fromSquare, to);
      }
    } else {
      const piece = board[row][col];
      if (piece) {
        setSelectedSquare(String.fromCharCode(97 + col) + (8 - row));
      }
    }
  };
  
  const isLightSquare = (row, col) => (row + col) % 2 === 0;
  
  const isSelected = (row, col) => {
    if (!selectedSquare) return false;
    const col_char = selectedSquare[0];
    const row_num = selectedSquare[1];
    return String.fromCharCode(97 + col) === col_char && (8 - row) === parseInt(row_num);
  };
  
  return (
    <View style={styles.container}>
      <View style={styles.board}>
        {board.map((row, rowIndex) => (
          <View key={rowIndex} style={styles.row}>
            {row.map((piece, colIndex) => {
              const isLight = isLightSquare(rowIndex, colIndex);
              const selected = isSelected(rowIndex, colIndex);
              
              return (
                <TouchableOpacity
                  key={`${rowIndex}-${colIndex}`}
                  style={[
                    styles.square,
                    { backgroundColor: selected ? '#ffd700' : (isLight ? '#f0d9b5' : '#b58863') }
                  ]}
                  onPress={() => handleSquarePress(rowIndex, colIndex)}
                >
                  {piece && (
                    <Text style={[
                      styles.piece,
                      { color: piece === piece.toUpperCase() ? '#fff' : '#000' }
                    ]}>
                      {PIECES[piece]}
                    </Text>
                  )}
                  {colIndex === 0 && (
                    <Text style={styles.rankLabel}>{8 - rowIndex}</Text>
                  )}
                  {rowIndex === 7 && (
                    <Text style={styles.fileLabel}>
                      {String.fromCharCode(97 + colIndex)}
                    </Text>
                  )}
                </TouchableOpacity>
              );
            })}
          </View>
        ))}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    alignItems: 'center',
    justifyContent: 'center',
  },
  board: {
    width: BOARD_SIZE,
    height: BOARD_SIZE,
    borderWidth: 2,
    borderColor: '#333',
  },
  row: {
    flexDirection: 'row',
  },
  square: {
    width: SQUARE_SIZE,
    height: SQUARE_SIZE,
    alignItems: 'center',
    justifyContent: 'center',
    position: 'relative',
  },
  piece: {
    fontSize: SQUARE_SIZE * 0.7,
    textShadowColor: 'rgba(0, 0, 0, 0.3)',
    textShadowOffset: { width: 1, height: 1 },
    textShadowRadius: 2,
  },
  rankLabel: {
    position: 'absolute',
    top: 2,
    left: 2,
    fontSize: 10,
    fontWeight: 'bold',
    color: '#666',
  },
  fileLabel: {
    position: 'absolute',
    bottom: 2,
    right: 2,
    fontSize: 10,
    fontWeight: 'bold',
    color: '#666',
  },
});
