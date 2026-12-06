import os
import tempfile
import time
import unittest

from cards_app import create_app
from cards_app.db import connect
from cards_app.subscription import TRIAL_MS, sub_status


class SubStatusTest(unittest.TestCase):
    def test_cases(self):
        now = int(time.time() * 1000)
        h = 3600 * 1000
        cases = [
            ("новый без триала", 0, 0, "basic"),
            ("триал идёт", now - h + TRIAL_MS, now - h, "trial"),
            ("триал истёк", now - 28 * h, now - 100 * h, "basic"),
            ("оплачено", now + 30 * 24 * h, now - 100 * h, "pro"),
            ("оплачено без триала", now + 24 * h, 0, "pro"),
        ]
        for name, paid, trial, want in cases:
            self.assertEqual(sub_status(paid, trial, now), want, name)


class ApiTest(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.app = create_app({"DB_PATH": os.path.join(self.dir.name, "t.db"),
                               "DEV_LOGIN": True, "TESTING": True})

    def tearDown(self):
        self.dir.cleanup()

    def login(self, name, device="dev-1"):
        c = self.app.test_client()
        r = c.post("/api/auth/dev", json={"name": name, "deviceId": device})
        self.assertEqual(r.status_code, 200)
        return c

    def status(self, c):
        return c.get("/api/me").get_json()["status"]

    def test_requires_login(self):
        self.assertEqual(self.app.test_client().get("/api/folders").status_code, 401)

    def test_trial_once_per_device(self):
        self.assertEqual(self.status(self.login("anna", "d1")), "trial")
        self.assertEqual(self.status(self.login("boris", "d1")), "basic")
        self.assertEqual(self.status(self.login("clara", "d2")), "trial")
        self.assertEqual(self.status(self.login("dima", "")), "basic")

    def test_relogin_same_user(self):
        c1 = self.login("anna", "d1")
        id1 = c1.get("/api/me").get_json()["id"]
        c2 = self.login("Anna", "d9")  # тот же аккаунт, другое устройство
        self.assertEqual(c2.get("/api/me").get_json()["id"], id1)

    def make_folder_with_cards(self, c, n=5):
        fid = c.post("/api/folders", json={"name": "Тест"}).get_json()["id"]
        for i in range(n):
            self.assertEqual(c.post(f"/api/folders/{fid}/cards",
                                    json={"front": f"w{i}", "back": f"t{i}"}).status_code, 201)
        return fid

    def expire_trial(self, name):
        conn = connect(self.app)
        conn.execute("UPDATE users SET paid_until = 1 WHERE lower(name) = ?", (name,))
        conn.commit()
        conn.close()

    def test_import_is_pro_only(self):
        c = self.login("anna", "d1")
        fid = self.make_folder_with_cards(c, 0)
        r = c.post(f"/api/folders/{fid}/import", json={"text": "cat;кот\ndog;собака\nбез разделителя"})
        self.assertEqual(r.get_json(), {"imported": 2})  # триал = PRO

        self.expire_trial("anna")
        r = c.post(f"/api/folders/{fid}/import", json={"text": "a;b"})
        self.assertEqual(r.status_code, 402)
        self.assertEqual(r.get_json()["code"], "pro_required")

    def test_results_rules(self):
        c = self.login("anna", "d1")
        fid = self.make_folder_with_cards(c)
        post = lambda **kw: c.post("/api/results", json={"folderId": fid, "mode": "test",
                                                        "totalMs": 20000, "ok": 5, "questions": 5, **kw})
        self.assertTrue(post().get_json()["ranked"])
        self.assertFalse(post(ok=3).get_json()["ranked"])        # точность < 80%
        self.assertEqual(post(totalMs=100).status_code, 400)     # нереально быстро
        self.assertEqual(post(ok=9).status_code, 400)
        self.assertEqual(post(mode="nope").status_code, 400)
        self.assertEqual(post(mode="sprint").status_code, 200)   # триал = PRO
        self.expire_trial("anna")
        self.assertEqual(post(mode="sprint").status_code, 402)   # Free в PRO-режим не может
        self.assertEqual(post(mode="test").status_code, 200)     # а в тест — может

    def test_sprint_result_time_floor(self):
        # Античит: быстрее 300 мс на вопрос нереально — грань ровно на пороге.
        c = self.login("anna", "d1")
        fid = self.make_folder_with_cards(c, 5)
        post = lambda ms: c.post("/api/results", json={"folderId": fid, "mode": "sprint",
                                                        "totalMs": ms, "ok": 5, "questions": 5})
        self.assertEqual(post(1500).status_code, 200)  # 5 * 300 — допустимо
        self.assertEqual(post(1499).status_code, 400)  # на 1 мс быстрее — отбраковка
        self.assertTrue(post(1500).get_json()["ranked"])

    def test_password_login_seeded_account(self):
        c = self.app.test_client()
        r = c.post("/api/auth/login", json={"login": "misha", "password": "admin"})
        self.assertEqual(r.status_code, 200)
        me = c.get("/api/me").get_json()
        self.assertEqual(me["name"], "misha")
        self.assertEqual(me["status"], "trial")  # первый вход = новый аккаунт → триал

    def test_password_login_case_and_relogin(self):
        c = self.app.test_client()
        self.assertEqual(
            c.post("/api/auth/login", json={"login": "MISHA", "password": "admin"}).status_code, 200)
        id1 = c.get("/api/me").get_json()["id"]
        c2 = self.app.test_client()
        self.assertEqual(
            c2.post("/api/auth/login", json={"login": "misha", "password": "admin"}).status_code, 200)
        self.assertEqual(c2.get("/api/me").get_json()["id"], id1)  # тот же аккаунт

    def test_password_login_rejects_bad(self):
        c = self.app.test_client()
        self.assertEqual(
            c.post("/api/auth/login", json={"login": "misha", "password": "wrong"}).status_code, 401)
        self.assertEqual(
            c.post("/api/auth/login", json={"login": "nobody", "password": "admin"}).status_code, 401)
        self.assertEqual(
            c.post("/api/auth/login", json={"login": "", "password": ""}).status_code, 400)

    def test_password_stored_as_hash(self):
        conn = connect(self.app)
        row = conn.execute("SELECT password_hash FROM password_logins WHERE login = 'misha'").fetchone()
        conn.close()
        self.assertTrue(row["password_hash"].startswith("pbkdf2$"))
        self.assertNotIn("admin", row["password_hash"])  # в БД нет открытого пароля

    def test_password_login_disabled_without_dev_login(self):
        app = create_app({"DB_PATH": os.path.join(self.dir.name, "p.db"),
                          "DEV_LOGIN": False, "TESTING": True})
        c = app.test_client()
        self.assertEqual(
            c.post("/api/auth/login", json={"login": "misha", "password": "admin"}).status_code, 404)
        self.assertEqual(
            c.post("/api/auth/dev", json={"name": "x", "deviceId": "d"}).status_code, 404)

    def test_leaderboard_best_per_user(self):
        c = self.login("anna", "d1")
        fid = self.make_folder_with_cards(c)
        for total in (30000, 20000):
            c.post("/api/results", json={"folderId": fid, "mode": "test", "totalMs": total, "ok": 5, "questions": 5})
        rows = c.get("/api/leaderboard?mode=test&sort=total").get_json()
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0]["totalMs"], 20000)
        self.assertEqual(c.get("/api/leaderboard?mode=sprint").get_json(), [])

    def test_cannot_touch_foreign_folder(self):
        a = self.login("anna", "d1")
        b = self.login("boris", "d2")
        fid = self.make_folder_with_cards(a)
        self.assertEqual(b.get(f"/api/folders/{fid}/cards").status_code, 404)
        self.assertEqual(b.post(f"/api/folders/{fid}/cards", json={"front": "x", "back": "y"}).status_code, 404)

    def test_index_served(self):
        r = self.app.test_client().get("/")
        self.assertEqual(r.status_code, 200)
        self.assertIn("Карточки".encode(), r.data)
        r.close()


if __name__ == "__main__":
    unittest.main()
