FROM mcr.microsoft.com/playwright/python:v1.58.0-noble
WORKDIR /bridge
COPY bridge.py /bridge/bridge.py
COPY client_tools.py /bridge/client_tools.py
ENV PYTHONDONTWRITEBYTECODE=1 ZCODE_BRIDGE_DATA=/data
CMD ["python3", "/bridge/bridge.py"]
