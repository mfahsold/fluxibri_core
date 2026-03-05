# Build static web assets
FROM node:20-alpine AS build

WORKDIR /app

COPY app/package.json app/package-lock.json* ./
RUN if [ -f package-lock.json ]; then npm ci; else npm install; fi

COPY app/ .
RUN npx expo export --platform web --output-dir web-build

# Serve with nginx
FROM nginx:1.27-alpine

RUN mkdir -p /var/cache/nginx /var/run \
	&& chown -R 101:101 /var/cache/nginx /var/run

COPY nginx-main.conf /etc/nginx/nginx.conf
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/web-build /usr/share/nginx/html

EXPOSE 80

CMD ["nginx", "-g", "daemon off;"]
