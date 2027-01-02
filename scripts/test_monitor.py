from monitor import Alerts, sample
import unittest


class Monitoring(unittest.TestCase):
    def test_delivery(self):
        a = Alerts()
        sent = []
        c = {"after": 2, "telegram": True, "email": True}
        for issues in ({"test"}, {"test"}, {"test"}, set(), set()):
            a.tick(c, issues, lambda _, ch, msg: sent.append((ch, msg)))
        self.assertEqual(len(sent), 4)
        self.assertIn("OK", sent[-1][1])

    def test_no_false_recovery(self):
        a = Alerts()
        sent = []
        for issues in [{"node_sync"}, {"api_unavailable"}, {"api_unavailable"}]:
            a.tick(
                {"after": 1, "email": True}, issues, lambda _, ch, msg: sent.append(msg)
            )
        self.assertEqual(
            sent, ["Numen Pool ALERT node_sync", "Numen Pool ALERT api_unavailable"]
        )

    def test_probe(self):
        values, issues = sample(
            {"watch": [{"wallet": "test", "rig": "one"}]},
            200,
            lambda url: {
                "runtimeStatus": "ready",
                "runtimeTransactionVersion": 2,
                "runtimeCheckedAt": 190,
                "payoutCallReady": True,
                "payoutStatus": "degraded",
                "activeRigs": [],
                "network": {"status": "available", "updatedAt": 200},
                "chainReady": True,
            },
        )
        self.assertEqual(issues, {"payout_review", "worker_offline_1"})
        self.assertEqual(values["runtime_transaction_version"], 2)
        self.assertNotIn("test", str(values))


if __name__ == "__main__":
    unittest.main()
