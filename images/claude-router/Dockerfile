FROM node:20-slim

WORKDIR /app

RUN npm install -g @musistudio/claude-code-router

# Create config directory for node user
RUN mkdir -p /home/node/.claude-code-router && chown -R node:node /home/node/.claude-code-router

USER node

ENV HOST=0.0.0.0
ENV PORT=8100

EXPOSE 8100

# Run in server mode
ENTRYPOINT ["ccr", "start"]
