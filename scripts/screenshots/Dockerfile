# The tools of the README screenshots (run.sh beside this file): Chromium with Playwright, and sharp for the WebP
# files. The image has no fonts of its own for the app's texts: run.sh mounts a folder of fonts at /fonts (fonts.conf).
FROM mcr.microsoft.com/playwright:v1.65.2-noble
COPY fonts.conf /etc/fonts/local.conf
WORKDIR /tool
RUN npm install --no-audit --no-fund playwright@1.65.2 sharp@0.34.5
