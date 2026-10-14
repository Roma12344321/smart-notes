-- Одноразовое слияние легаси-аккаунтов (созданы до Telegram-входа, без
-- oauth-связки, недостижимы для логина). Идемпотентно: повторный запуск
-- меняет 0 строк.
--
-- 1) Кирилл: 5 заметок + история со слитой сироты slsrvkirill
--    на его рабочий аккаунт tg_450823711 (id из initData/JWT).
UPDATE notes          SET user_id = '01a13940-d017-78bf-ad56-560b6a29e61b'::uuid WHERE user_id = '01a12c7b-f9f1-7d06-bb2c-8cd50a89035b'::uuid;
UPDATE note_labels    SET user_id = '01a13940-d017-78bf-ad56-560b6a29e61b'::uuid WHERE user_id = '01a12c7b-f9f1-7d06-bb2c-8cd50a89035b'::uuid;
UPDATE files          SET user_id = '01a13940-d017-78bf-ad56-560b6a29e61b'::uuid WHERE user_id = '01a12c7b-f9f1-7d06-bb2c-8cd50a89035b'::uuid;
UPDATE messages       SET user_id = '01a13940-d017-78bf-ad56-560b6a29e61b'::uuid WHERE user_id = '01a12c7b-f9f1-7d06-bb2c-8cd50a89035b'::uuid;
UPDATE product_events SET user_id = '01a13940-d017-78bf-ad56-560b6a29e61b' WHERE user_id = '01a12c7b-f9f1-7d06-bb2c-8cd50a89035b';
UPDATE graph_entities SET user_id = '01a13940-d017-78bf-ad56-560b6a29e61b'::uuid WHERE user_id = '01a12c7b-f9f1-7d06-bb2c-8cd50a89035b'::uuid;
UPDATE graph_facts    SET user_id = '01a13940-d017-78bf-ad56-560b6a29e61b'::uuid WHERE user_id = '01a12c7b-f9f1-7d06-bb2c-8cd50a89035b'::uuid;

-- страховка: не удалять пользователя, если у него что-то осталось
-- (все его данные перенесены выше; guard на всякий случай)
DELETE FROM users u WHERE u.id = '01a12c7b-f9f1-7d06-bb2c-8cd50a89035b'::uuid
  AND NOT EXISTS (SELECT 1 FROM notes n WHERE n.user_id = u.id)
  AND NOT EXISTS (SELECT 1 FROM oauth_connections c WHERE c.user_id = u.id);

-- 2) Пустая сирота rom_mart (заметок и связей нет)
DELETE FROM users u WHERE u.id = '01a12cd2-ec09-75b2-95ac-cd53e1d83ac6'::uuid
  AND NOT EXISTS (SELECT 1 FROM notes n WHERE n.user_id = u.id)
  AND NOT EXISTS (SELECT 1 FROM oauth_connections c WHERE c.user_id = u.id);
