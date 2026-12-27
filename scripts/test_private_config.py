import importlib.util
import json
import unittest
from pathlib import Path

spec = importlib.util.spec_from_file_location('private_config', Path(__file__).with_name('private-config.py'))
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)

class SetupTest(unittest.TestCase):
    def test_render(self):
        base = json.loads((m.ROOT / 'config.numen.example.json').read_text())
        values = dict(zip(m.KEYS, ['Example Pool', 'nu2eF74vPT2U7r2zB193g9SCsZJ7xFToFUtqso9rgsfhyLz6h', '0.9', 'http://127.0.0.1:9944', '/tmp/numen-test/shares.jsonl', '5', '10', '0.5', '', '200', 'pool.example.com']))
        c = m.render(values, base)
        self.assertTrue(c['disablePayment'])
        self.assertTrue(c['numen']['payouts']['enabled'])
        self.assertEqual(c['numen']['accounting']['feeBps'], 90)
        self.assertEqual(c['numen']['accounting']['soloFeeBps'], 50)
        self.assertEqual(c['numen']['payouts']['intervalSeconds'], 600)
        self.assertEqual(c['api']['publicHost'], 'pool.example.com')
        self.assertEqual(c['numen']['accounting']['minimumPayoutAtomic'], str(5*10**18))
        values['POOL_PUBLIC_HOST'] = 'https://example.com:3032'
        with self.assertRaises(ValueError): m.render(values, base)

    def test_invalid_fields(self):
        base = json.loads((m.ROOT / 'config.numen.example.json').read_text())
        for key, value in [('POOL_FEE_PERCENT','101'), ('SOLO_FEE_PERCENT','NaN'), ('POOL_PUBLIC_HOST','999.1.1.1'), ('NODE_RPC_URL','http://localhost:99999'), ('POOL_WALLET_ADDRESS','0x1234'), ('PAYOUT_INTERVAL_MINUTES','0'), ('PAYOUT_INTERVAL_MINUTES','2'), ('MINIMUM_PAYOUT_NUMN','101'), ('DAILY_SIGN_LIMIT_NUMN','0.5'), ('DAILY_SIGN_LIMIT_NUMN','172800.01'), ('DAILY_SIGN_LIMIT_NUMN','-1'), ('JOURNAL_PATH','relative')]:
            with self.subTest(key=key), self.assertRaises(ValueError):
                m.validate_field(key, value, {'MINIMUM_PAYOUT_NUMN':'1'}, base)

    def test_daily_limit(self):
        base = json.loads((m.ROOT / 'config.numen.example.json').read_text())
        for v in ('0', '172800', '1'):
            m.validate_field('DAILY_SIGN_LIMIT_NUMN', v, {'MINIMUM_PAYOUT_NUMN':'1'}, base)

if __name__ == '__main__': unittest.main()
