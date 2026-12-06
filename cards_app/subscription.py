import time

# Триал — ровно 72 часа (259 200 000 мс) с момента первого входа.
TRIAL_MS = 72 * 3600 * 1000

PRO_MODES = {"sprint", "dict", "asm"}
VALID_MODES = PRO_MODES | {"test"}


def now_ms():
    return int(time.time() * 1000)


def sub_status(paid_until, trial_used_at, now=None):
    """'basic' | 'trial' | 'pro'.

    ЕДИНСТВЕННОЕ место, где решается, есть ли у пользователя PRO.
    И ответ /api/me, и все серверные проверки опираются на него.
    """
    now = now_ms() if now is None else now
    if paid_until <= now:
        return "basic"
    if trial_used_at > 0 and paid_until <= trial_used_at + TRIAL_MS:
        return "trial"
    return "pro"


def user_status(user):
    return sub_status(user["paid_until"], user["trial_used_at"])
