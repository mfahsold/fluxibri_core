# Contributing to Visual Chess Opener Trainer

Thank you for your interest in contributing! This document provides guidelines for contributing to the project.

## Development Setup

1. Fork the repository
2. Clone your fork: `git clone https://github.com/YOUR_USERNAME/visual_chess_opener.git`
3. Install dependencies: `npm install`
4. Create a branch: `git checkout -b feature/your-feature-name`
5. Start development server: `npm start`

## Code Style

- Use meaningful variable and function names
- Follow React/React Native best practices
- Add comments for complex logic
- Keep components focused and reusable

## Testing

- Test on web, iOS, and Android when possible
- Verify chess move logic is correct
- Check UI responsiveness on different screen sizes
- Test gamification features (points, achievements)

## Pull Request Process

1. Update documentation if needed
2. Test your changes thoroughly
3. Commit with clear, descriptive messages
4. Push to your fork
5. Create a Pull Request with description of changes

## Adding New Chess Openings

To add new openings to the database:

1. Edit `src/data/openings.js`
2. Follow the existing structure:
   ```javascript
   "move": {
     name: "Opening Name",
     eco: "ECO Code",
     description: "Description",
     pros: ["pro1", "pro2"],
     cons: ["con1", "con2"],
     popularity: 85,
     difficulty: "beginner|intermediate|advanced",
     variations: { /* nested moves */ }
   }
   ```
3. Include ECO codes when possible
4. Provide accurate pros/cons analysis

## Ideas for Contributions

- Add more chess openings and variations
- Improve 3D visualization
- Add new achievements
- Implement multiplayer mode
- Create opening quizzes
- Add sound effects
- Improve UI/UX
- Add translations
- Write tests
- Improve documentation

## Community Guidelines

- Be respectful and constructive
- Help others learn
- Share knowledge about chess openings
- Report bugs and suggest improvements

## Questions?

Open an issue for discussion or clarification.

Thank you for contributing! ♟️
