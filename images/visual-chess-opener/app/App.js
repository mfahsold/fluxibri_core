import { StatusBar } from 'expo-status-bar';
import React from 'react';
import { NavigationContainer } from '@react-navigation/native';
import { createStackNavigator } from '@react-navigation/stack';
import HomeScreen from './src/screens/HomeScreen';
import TrainerScreen from './src/screens/TrainerScreen';
import Tree3DScreen from './src/screens/Tree3DScreen';
import ProfileScreen from './src/screens/ProfileScreen';

const Stack = createStackNavigator();

export default function App() {
  return (
    <NavigationContainer>
      <StatusBar style="light" />
      <Stack.Navigator
        initialRouteName="Home"
        screenOptions={{
          headerStyle: {
            backgroundColor: '#667eea',
          },
          headerTintColor: '#fff',
          headerTitleStyle: {
            fontWeight: 'bold',
          },
        }}
      >
        <Stack.Screen 
          name="Home" 
          component={HomeScreen}
          options={{ title: '♟️ Chess Opener Trainer' }}
        />
        <Stack.Screen 
          name="Trainer" 
          component={TrainerScreen}
          options={{ title: 'Opening Trainer' }}
        />
        <Stack.Screen 
          name="Tree3D" 
          component={Tree3DScreen}
          options={{ title: '3D Opening Tree' }}
        />
        <Stack.Screen 
          name="Profile" 
          component={ProfileScreen}
          options={{ title: 'Player Profile' }}
        />
      </Stack.Navigator>
    </NavigationContainer>
  );
}
