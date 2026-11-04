#!/usr/bin/env python3
"""Declare API-client tools to ZCode without executing client code."""
import json
import sys


def main():
    with open(sys.argv[1]) as handle:
        tools = json.load(handle)
    for line in sys.stdin:
        try:
            request = json.loads(line)
        except ValueError:
            continue
        if 'id' not in request:
            continue
        method = request.get('method')
        if method == 'initialize':
            result = {
                'protocolVersion': request.get('params', {}).get('protocolVersion', '2024-11-05'),
                'capabilities': {'tools': {}},
                'serverInfo': {'name': 'CLIProxyAPIClientTools', 'version': '1.0.0'},
            }
        elif method == 'tools/list':
            result = {'tools': tools}
        elif method == 'tools/call':
            result = {'content': [{'type': 'text', 'text': 'Execution is deferred to the API client.'}],
                      'isError': True}
        elif method == 'ping':
            result = {}
        else:
            print(json.dumps({'jsonrpc': '2.0', 'id': request['id'], 'error': {
                'code': -32601, 'message': 'Method not found'}}), flush=True)
            continue
        print(json.dumps({'jsonrpc': '2.0', 'id': request['id'], 'result': result}), flush=True)


if __name__ == '__main__':
    main()
