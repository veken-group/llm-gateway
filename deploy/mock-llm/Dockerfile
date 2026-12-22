FROM python:3.12-alpine

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1

WORKDIR /app

COPY server.py /app/server.py

RUN adduser -D -H -s /sbin/nologin mockllm
USER mockllm

EXPOSE 18091

HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=5 \
  CMD ["python", "-c", "import sys, urllib.request; sys.exit(0 if urllib.request.urlopen('http://127.0.0.1:18091/health', timeout=2).status == 200 else 1)"]

CMD ["python", "/app/server.py"]
