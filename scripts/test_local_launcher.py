"""No real node, network dependency, signer or payment."""
import contextlib
import json
import runpy
import subprocess
import unittest
from pathlib import Path
from unittest.mock import patch

import rpc_preflight as rpc

local = runpy.run_path(str(Path(__file__).with_name('live-local.py')))
wallet = 'nu' + 'A' * 47


class LocalStart(unittest.TestCase):
    def test_retry(self):
        config = {'numen': {'genesisHash': rpc.MAINNET}, 'poolAddress': {}}
        responses = [rpc.MAINNET, {'isSyncing': True}, {'isSyncing': False},
                     ValueError('9001 no mining task available yet'),
                     {'miner': wallet, 'protocol': 'poscan-v1'}, rpc.MAINNET]
        with patch.object(rpc, 'rpc', side_effect=responses) as calls, patch('time.sleep'), contextlib.ExitStack() as stack:
            self.assertEqual(local['connect'](config, stack), wallet)
            self.assertTrue(all(c.args[0][0] == '127.0.0.1' for c in calls.call_args_list))
            self.assertEqual(config['poolAddress']['address'], wallet)

    def test_wrong_chain_stops(self):
        with patch.object(rpc, 'rpc', return_value='0x00') as calls, contextlib.ExitStack() as stack:
            with self.assertRaisesRegex(ValueError, 'Unexpected chain'):
                local['connect']({'numen': {'genesisHash': rpc.MAINNET}}, stack)
            self.assertEqual(calls.call_count, 1)

    def test_windows_local_only(self):
        data = json.dumps({'result': rpc.MAINNET}).encode()
        with local['WindowsLoopback'](('127.0.0.1', 0), 'curl.exe') as relay, patch('subprocess.run') as run:
            run.return_value = subprocess.CompletedProcess([], 0, data)
            self.assertEqual(relay.forward(b'{}'), (200, data))
            args = run.call_args.args[0]
            self.assertEqual(args[-1], 'http://127.0.0.1:9944/')
            self.assertIn('--noproxy', args)
            self.assertNotIn('--location', args)
            self.assertEqual(run.call_args.kwargs['input'], b'{}')


if __name__ == '__main__':
    unittest.main()
