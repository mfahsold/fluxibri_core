import React, { useState } from 'react';
import {
  View,
  Text,
  StyleSheet,
  ScrollView,
  TouchableOpacity,
  Dimensions,
} from 'react-native';
import { chessOpenings } from '../data/openings';

const { width } = Dimensions.get('window');

// Recursive tree node component
function TreeNode({ move, data, depth = 0, onPress }) {
  const [expanded, setExpanded] = useState(depth === 0);
  
  const hasChildren = (data.variations && Object.keys(data.variations).length > 0) ||
                       (data.nextMoves && Object.keys(data.nextMoves).length > 0);
  
  const getColorByDepth = (d) => {
    const colors = ['#667eea', '#764ba2', '#f093fb', '#4facfe', '#00f2fe'];
    return colors[d % colors.length];
  };
  
  const marginLeft = depth * 20;
  
  return (
    <View style={[styles.nodeContainer, { marginLeft }]}>
      <TouchableOpacity
        style={[styles.node, { backgroundColor: getColorByDepth(depth) }]}
        onPress={() => {
          if (hasChildren) setExpanded(!expanded);
          onPress && onPress(move, data);
        }}
      >
        <View style={styles.nodeHeader}>
          <Text style={styles.nodeMove}>{move}</Text>
          {hasChildren && (
            <Text style={styles.expandIcon}>{expanded ? '▼' : '▶'}</Text>
          )}
        </View>
        <Text style={styles.nodeName}>{data.name}</Text>
        {data.popularity && (
          <Text style={styles.nodePopularity}>
            Popularity: {data.popularity}%
          </Text>
        )}
      </TouchableOpacity>
      
      {expanded && hasChildren && (
        <View style={styles.childrenContainer}>
          {data.variations && Object.keys(data.variations).map((childMove) => (
            <TreeNode
              key={childMove}
              move={childMove}
              data={data.variations[childMove]}
              depth={depth + 1}
              onPress={onPress}
            />
          ))}
          {data.nextMoves && Object.keys(data.nextMoves).map((childMove) => (
            <TreeNode
              key={childMove}
              move={childMove}
              data={data.nextMoves[childMove]}
              depth={depth + 1}
              onPress={onPress}
            />
          ))}
        </View>
      )}
    </View>
  );
}

export default function Tree3DScreen() {
  const [selectedOpening, setSelectedOpening] = useState(null);
  
  const handleNodePress = (move, data) => {
    setSelectedOpening({ move, ...data });
  };
  
  return (
    <View style={styles.container}>
      <View style={styles.infoBox}>
        <Text style={styles.infoTitle}>Interactive Opening Tree</Text>
        <Text style={styles.infoText}>
          Tap to expand branches and explore different chess openings.{'\n'}
          Each color represents a different depth in the opening tree.
        </Text>
      </View>
      
      <ScrollView style={styles.treeContainer}>
        <View style={styles.treeContent}>
          <Text style={styles.rootLabel}>Starting Position</Text>
          {Object.keys(chessOpenings).map((move) => (
            <TreeNode
              key={move}
              move={move}
              data={chessOpenings[move]}
              depth={0}
              onPress={handleNodePress}
            />
          ))}
        </View>
      </ScrollView>
      
      {selectedOpening && (
        <View style={styles.detailsPanel}>
          <ScrollView>
            <Text style={styles.detailsTitle}>
              {selectedOpening.move}: {selectedOpening.name}
            </Text>
            {selectedOpening.eco && (
              <Text style={styles.detailsEco}>ECO: {selectedOpening.eco}</Text>
            )}
            <Text style={styles.detailsDescription}>
              {selectedOpening.description}
            </Text>
            
            {selectedOpening.pros && selectedOpening.pros.length > 0 && (
              <View style={styles.detailsSection}>
                <Text style={styles.detailsSectionTitle}>✅ Pros:</Text>
                {selectedOpening.pros.map((pro, idx) => (
                  <Text key={idx} style={styles.detailsListItem}>• {pro}</Text>
                ))}
              </View>
            )}
            
            {selectedOpening.cons && selectedOpening.cons.length > 0 && (
              <View style={styles.detailsSection}>
                <Text style={styles.detailsSectionTitle}>⚠️ Cons:</Text>
                {selectedOpening.cons.map((con, idx) => (
                  <Text key={idx} style={styles.detailsListItem}>• {con}</Text>
                ))}
              </View>
            )}
            
            <TouchableOpacity
              style={styles.closeButton}
              onPress={() => setSelectedOpening(null)}
            >
              <Text style={styles.closeButtonText}>Close</Text>
            </TouchableOpacity>
          </ScrollView>
        </View>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    flex: 1,
    backgroundColor: '#f5f5f5',
  },
  infoBox: {
    backgroundColor: '#667eea',
    padding: 15,
    margin: 15,
    borderRadius: 10,
  },
  infoTitle: {
    fontSize: 18,
    fontWeight: 'bold',
    color: 'white',
    marginBottom: 10,
  },
  infoText: {
    fontSize: 14,
    color: 'white',
    lineHeight: 20,
  },
  treeContainer: {
    flex: 1,
  },
  treeContent: {
    padding: 15,
  },
  rootLabel: {
    fontSize: 20,
    fontWeight: 'bold',
    color: '#333',
    marginBottom: 15,
    textAlign: 'center',
  },
  nodeContainer: {
    marginVertical: 5,
  },
  node: {
    borderRadius: 10,
    padding: 12,
    marginVertical: 3,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 2 },
    shadowOpacity: 0.2,
    shadowRadius: 4,
    elevation: 3,
  },
  nodeHeader: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    marginBottom: 5,
  },
  nodeMove: {
    fontSize: 16,
    fontWeight: 'bold',
    color: 'white',
  },
  expandIcon: {
    fontSize: 12,
    color: 'white',
  },
  nodeName: {
    fontSize: 14,
    color: 'white',
    marginBottom: 3,
  },
  nodePopularity: {
    fontSize: 12,
    color: 'white',
    opacity: 0.8,
  },
  childrenContainer: {
    borderLeftWidth: 2,
    borderLeftColor: '#ddd',
    marginLeft: 10,
  },
  detailsPanel: {
    position: 'absolute',
    bottom: 0,
    left: 0,
    right: 0,
    backgroundColor: 'white',
    borderTopLeftRadius: 20,
    borderTopRightRadius: 20,
    padding: 20,
    maxHeight: '60%',
    shadowColor: '#000',
    shadowOffset: { width: 0, height: -4 },
    shadowOpacity: 0.3,
    shadowRadius: 8,
    elevation: 10,
  },
  detailsTitle: {
    fontSize: 20,
    fontWeight: 'bold',
    color: '#333',
    marginBottom: 5,
  },
  detailsEco: {
    fontSize: 14,
    color: '#667eea',
    marginBottom: 10,
  },
  detailsDescription: {
    fontSize: 16,
    color: '#666',
    marginBottom: 15,
    lineHeight: 22,
  },
  detailsSection: {
    marginBottom: 15,
  },
  detailsSectionTitle: {
    fontSize: 16,
    fontWeight: 'bold',
    color: '#333',
    marginBottom: 8,
  },
  detailsListItem: {
    fontSize: 14,
    color: '#666',
    marginLeft: 10,
    marginBottom: 5,
    lineHeight: 20,
  },
  closeButton: {
    backgroundColor: '#667eea',
    borderRadius: 10,
    padding: 12,
    alignItems: 'center',
    marginTop: 10,
  },
  closeButtonText: {
    color: 'white',
    fontWeight: 'bold',
    fontSize: 16,
  },
});
