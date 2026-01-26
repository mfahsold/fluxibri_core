FROM node:20-slim

WORKDIR /app

RUN npm install -g @musistudio/claude-code-router

# Create config directory for node user
RUN mkdir -p /home/node/.claude-code-router && chown -R node:node /home/node/.claude-code-router

USER node

EXPOSE 8100

# Run in server mode (default port 8100)
# 'ccr start' might be what's needed, but let's check what binary does
# According to musistudio/claude-code-router readme, it hosts an OpenAI compatible API
ENTRYPOINT ["ccr", "start", "--port", "8100"]
