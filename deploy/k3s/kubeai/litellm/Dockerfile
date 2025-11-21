# Use a slim Python image as a base
FROM python:3.11-slim

# Set the working directory
WORKDIR /app

# Install liteLLM with the Petals dependency
# Using --no-cache-dir to keep the image size down
RUN pip install --no-cache-dir "litellm[petals]"

# Expose the port the server will run on
EXPOSE 8000

# The command to run liteLLM. It will look for a configuration file
# at the path specified by the --config flag. We will provide this
# file using a Kubernetes ConfigMap.
CMD ["litellm", "--config", "/config/config.yaml"]
