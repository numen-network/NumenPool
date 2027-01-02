import importlib.util
import json
import unittest
from unittest.mock import patch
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

    def test_daily_wizard(self):
        values = {"MINIMUM_PAYOUT_NUMN":"1"}
        with patch("builtins.input",side_effect=[""]):
            m.ask_daily(values)
        self.assertEqual(values["DAILY_PAYOUT_ENABLED"],"false")
        with patch("builtins.input",side_effect=["bad","yes","0","1.1","0.125"]):
            m.ask_daily(values)
        self.assertEqual(values["DAILY_PAYOUT_ENABLED"],"true")
        self.assertEqual(values["DAILY_MINIMUM_PAYOUT_NUMN"],"0.125")
        self.assertEqual(m.daily_minimum("0.000000000000000001","1"),"1")
        for v in ["-1","NaN","0","0.0000000000000000001","5",""]:
            with self.assertRaises(ValueError):m.daily_minimum(v,"1")

    def test_daily_render(self):
        base = json.loads((m.ROOT / 'config.numen.example.json').read_text())
        vals=dict(zip(m.KEYS, ['Example', 'nu2eF74vPT2U7r2zB193g9SCsZJ7xFToFUtqso9rgsfhyLz6h', '1', 'http://127.0.0.1:9944', '/tmp/test/shares.jsonl', '1', '10', '1', '', '200', 'pool.example.com']))
        self.assertFalse(m.render(vals,base)["numen"]["payouts"]["dailyPayoutEnabled"])
        vals.update(DAILY_PAYOUT_ENABLED="true",DAILY_MINIMUM_PAYOUT_NUMN="0.123456789012345678")
        result=m.render(vals,base)["numen"]["payouts"]
        self.assertTrue(result["dailyPayoutEnabled"])
        self.assertEqual(result["dailyMinimumPayoutAtomic"],"123456789012345678")
        self.assertEqual(result["dailySignAtomic"],str(200*10**18))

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
