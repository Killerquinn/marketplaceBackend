-- Demo catalog. Safe to run again: existing rows are kept, only banners are updated.
-- Run it with: go run ./eneba/seed. The command adds the keys, because SQL can't encrypt them.

INSERT INTO platforms (slug, name) VALUES
    ('steam', 'Steam'), ('xbox', 'Xbox'), ('psn', 'PlayStation'),
    ('nintendo', 'Nintendo'), ('epic', 'Epic Games'), ('other', 'Other')
ON CONFLICT DO NOTHING;

INSERT INTO regions (code, name) VALUES
    ('GLOBAL', 'Global'), ('EUROPE', 'Europe'),
    ('NORTH_AMERICA', 'North America'), ('UNITED_KINGDOM', 'United Kingdom')
ON CONFLICT DO NOTHING;

INSERT INTO sellers (id, name, rating) VALUES
    ('00000000-0000-4000-8000-000000000001', 'KeyHarbor', 4.91),
    ('00000000-0000-4000-8000-000000000002', 'PixelVault', 4.76),
    ('00000000-0000-4000-8000-000000000003', 'GameLoot', 4.58),
    ('00000000-0000-4000-8000-000000000004', 'NordicKeys', 4.83),
    ('00000000-0000-4000-8000-000000000005', 'CodeCastle', 4.32)
ON CONFLICT DO NOTHING;

-- sales: sold keys to create. stock: 'yes', 'none' (sold out) or 'inactive' (offers switched off).
CREATE TEMP TABLE seed_products (
    slug TEXT, title TEXT, product_type TEXT, platform TEXT, region TEXT, steam_app INT,
    price INT, list_price INT, sales INT, days_ago INT, stock TEXT
) ON COMMIT DROP;

INSERT INTO seed_products VALUES
    ('elden-ring-steam-global', 'Elden Ring', 'game', 'steam', 'GLOBAL', 1245620, 3499, 5999, 90, 300, 'yes'),
    ('elden-ring-xbox-europe', 'Elden Ring', 'game', 'xbox', 'EUROPE', 1245620, 3899, 5999, 35, 280, 'yes'),
    ('elden-ring-psn-north-america', 'Elden Ring', 'game', 'psn', 'NORTH_AMERICA', 1245620, 4199, 5999, 20, 270, 'yes'),
    ('the-witcher-3-wild-hunt-steam-global', 'The Witcher 3: Wild Hunt', 'game', 'steam', 'GLOBAL', 292030, 899, 2999, 110, 400, 'yes'),
    ('the-witcher-3-wild-hunt-goty-steam-europe', 'The Witcher 3: Wild Hunt - Game of the Year Edition', 'game', 'steam', 'EUROPE', 292030, 1174, 4999, 70, 390, 'yes'),
    ('cyberpunk-2077-steam-global', 'Cyberpunk 2077', 'game', 'steam', 'GLOBAL', 1091500, 2399, 5999, 85, 350, 'yes'),
    ('cyberpunk-2077-xbox-global', 'Cyberpunk 2077', 'game', 'xbox', 'GLOBAL', 1091500, 2199, 4999, 30, 340, 'yes'),
    ('red-dead-redemption-2-steam-global', 'Red Dead Redemption 2', 'game', 'steam', 'GLOBAL', 1174180, 1799, 5999, 95, 380, 'yes'),
    ('red-dead-redemption-2-xbox-europe', 'Red Dead Redemption 2', 'game', 'xbox', 'EUROPE', 1174180, 1650, 5999, 28, 370, 'yes'),
    ('grand-theft-auto-v-steam-global', 'Grand Theft Auto V', 'game', 'steam', 'GLOBAL', 271590, 1299, 2999, 120, 420, 'yes'),
    ('grand-theft-auto-v-xbox-global', 'Grand Theft Auto V', 'game', 'xbox', 'GLOBAL', 271590, 1099, 2999, 45, 410, 'yes'),
    ('baldurs-gate-3-steam-global', 'Baldur''s Gate 3', 'game', 'steam', 'GLOBAL', 1086940, 4299, 5999, 75, 200, 'yes'),
    ('stardew-valley-steam-global', 'Stardew Valley', 'game', 'steam', 'GLOBAL', 413150, 849, 1399, 60, 360, 'yes'),
    ('hollow-knight-steam-global', 'Hollow Knight', 'game', 'steam', 'GLOBAL', 367520, 699, 1479, 55, 365, 'yes'),
    ('hades-steam-global', 'Hades', 'game', 'steam', 'GLOBAL', 1145360, 999, 2450, 50, 330, 'yes'),
    ('terraria-steam-global', 'Terraria', 'game', 'steam', 'GLOBAL', 105600, 429, 975, 65, 430, 'yes'),
    ('valheim-steam-global', 'Valheim', 'game', 'steam', 'GLOBAL', 892970, 1049, 1950, 40, 310, 'yes'),
    ('hogwarts-legacy-steam-europe', 'Hogwarts Legacy', 'game', 'steam', 'EUROPE', 990080, 1899, 5999, 58, 180, 'yes'),
    ('god-of-war-steam-global', 'God of War', 'game', 'steam', 'GLOBAL', 1593500, 1999, 4999, 48, 260, 'yes'),
    ('marvels-spider-man-remastered-steam-global', 'Marvel''s Spider-Man Remastered', 'game', 'steam', 'GLOBAL', 1817070, 2299, 5999, 42, 240, 'yes'),
    ('dark-souls-iii-steam-global', 'Dark Souls III', 'game', 'steam', 'GLOBAL', 374320, 1999, 5999, 38, 390, 'yes'),
    ('sekiro-shadows-die-twice-steam-europe', 'Sekiro: Shadows Die Twice', 'game', 'steam', 'EUROPE', 814380, 2899, 5999, 26, 320, 'yes'),
    ('sid-meiers-civilization-vi-steam-global', 'Sid Meier''s Civilization VI', 'game', 'steam', 'GLOBAL', 289070, 499, 5999, 52, 400, 'yes'),
    ('rimworld-steam-global', 'RimWorld', 'game', 'steam', 'GLOBAL', 294100, 2699, NULL, 22, 290, 'yes'),
    ('factorio-steam-global', 'Factorio', 'game', 'steam', 'GLOBAL', 427520, 3200, NULL, 18, 285, 'yes'),
    ('portal-2-steam-global', 'Portal 2', 'game', 'steam', 'GLOBAL', 620, 199, 975, 44, 440, 'yes'),
    ('celeste-steam-global', 'Celeste', 'game', 'steam', 'GLOBAL', 504230, 499, 1950, 16, 345, 'yes'),
    ('horizon-zero-dawn-steam-europe', 'Horizon Zero Dawn Complete Edition', 'game', 'steam', 'EUROPE', 1151640, 1199, 4999, 24, 220, 'yes'),
    ('monster-hunter-world-steam-global', 'Monster Hunter: World', 'game', 'steam', 'GLOBAL', 582010, 999, 2999, 32, 355, 'yes'),
    ('resident-evil-4-steam-europe', 'Resident Evil 4', 'game', 'steam', 'EUROPE', 2050650, 1899, 3999, 36, 90, 'yes'),
    ('forza-horizon-5-xbox-global', 'Forza Horizon 5', 'game', 'xbox', 'GLOBAL', 1551360, 2999, 6999, 46, 60, 'yes'),
    ('steam-gift-card-20-eur-europe', 'Steam Gift Card 20 EUR', 'gift_card', 'steam', 'EUROPE', NULL, 2049, NULL, 80, 250, 'yes'),
    ('steam-gift-card-50-eur-europe', 'Steam Gift Card 50 EUR', 'gift_card', 'steam', 'EUROPE', NULL, 5099, NULL, 40, 250, 'yes'),
    ('playstation-store-gift-card-50-gbp-uk', 'PlayStation Store Gift Card 50 GBP', 'gift_card', 'psn', 'UNITED_KINGDOM', NULL, 5699, NULL, 15, 230, 'yes'),
    ('nintendo-eshop-card-25-eur-europe', 'Nintendo eShop Card 25 EUR', 'gift_card', 'nintendo', 'EUROPE', NULL, 2449, 2500, 27, 210, 'yes'),
    ('amazon-egift-card-10-eur-europe', 'Amazon eGift Card 10 EUR', 'egift_card', 'other', 'EUROPE', NULL, 1069, NULL, 12, 150, 'yes'),
    ('fortnite-1000-v-bucks-epic-global', 'Fortnite 1000 V-Bucks', 'in_game_currency', 'epic', 'GLOBAL', NULL, 749, 899, 68, 120, 'yes'),
    ('roblox-800-robux-global', 'Roblox 800 Robux', 'in_game_currency', 'other', 'GLOBAL', NULL, 899, 999, 72, 110, 'yes'),
    ('minecraft-1720-minecoins-global', 'Minecraft 1720 Minecoins', 'in_game_currency', 'other', 'GLOBAL', NULL, 799, 999, 21, 100, 'yes'),
    ('xbox-game-pass-ultimate-1-month-global', 'Xbox Game Pass Ultimate 1 Month', 'subscription', 'xbox', 'GLOBAL', NULL, 1149, 1799, 88, 45, 'yes'),
    ('playstation-plus-essential-3-months-europe', 'PlayStation Plus Essential 3 Months', 'subscription', 'psn', 'EUROPE', NULL, 2199, 2499, 33, 30, 'yes'),
    ('nintendo-switch-online-12-months-europe', 'Nintendo Switch Online 12 Months', 'subscription', 'nintendo', 'EUROPE', NULL, 1799, 1999, 19, 10, 'yes'),
    ('hades-xbox-europe', 'Hades', 'game', 'xbox', 'EUROPE', 1145360, 1199, 2450, 25, 200, 'none'),
    ('celeste-xbox-global', 'Celeste', 'game', 'xbox', 'GLOBAL', 504230, 599, 1950, 5, 200, 'inactive');

INSERT INTO products (slug, title, description, product_type, cover_url, platform_id, region_id, created_at)
SELECT s.slug, s.title,
       s.title || ' for ' || pl.name || '. Digital key, activates in: ' || r.name || '.',
       s.product_type,
       'https://cdn.cloudflare.steamstatic.com/steam/apps/' || s.steam_app || '/library_600x900.jpg',
       pl.id, r.id, now() - s.days_ago * interval '1 day'
FROM seed_products s
JOIN platforms pl ON pl.slug = s.platform
JOIN regions r ON r.code = s.region
ON CONFLICT DO NOTHING;

-- Every product gets 2 to 5 sellers. The first one is the cheapest, each next one costs 4% more.
INSERT INTO offers (product_id, seller_id, price_cents, list_price_cents, is_active)
SELECT p.id,
       ('00000000-0000-4000-8000-00000000000' || (1 + (length(s.slug) + n) % 5))::uuid,
       s.price + s.price * 4 * n / 100,
       CASE WHEN s.list_price >= s.price + s.price * 4 * n / 100 THEN s.list_price END,
       s.stock <> 'inactive'
FROM seed_products s
JOIN products p ON p.slug = s.slug
CROSS JOIN LATERAL generate_series(0, 1 + length(s.slug) % 4) AS n
ON CONFLICT DO NOTHING;

-- The keys to create. The command makes a code out of each name.
-- Sales are spread over about 14 months, with more of them recent, so every popularity period differs.
CREATE TEMP TABLE seed_keys ON COMMIT DROP AS
SELECT o.id AS offer_id, o.id || '-available-' || n AS name, 'available' AS status, NULL::timestamptz AS sold_at
FROM seed_products s
JOIN products p ON p.slug = s.slug
JOIN offers o ON o.product_id = p.id
CROSS JOIN generate_series(1, 5) AS n
WHERE s.stock <> 'none'
UNION ALL
SELECT o.id, o.id || '-sold-' || n, 'sold',
       now() - (abs(hashtext(s.slug || n)) % 1000 / 1000.0) ^ 2 * interval '420 days'
FROM seed_products s
JOIN products p ON p.slug = s.slug
CROSS JOIN LATERAL (SELECT id FROM offers WHERE product_id = p.id ORDER BY price_cents LIMIT 1) o
CROSS JOIN LATERAL generate_series(1, s.sales) AS n;


-- Fixed ids, because banners have no other unique column. Unlike the rest, existing banners are updated.
-- The New Year banner gives its place to Elden Ring on 15 January. Pictures in /banners/ are served by the frontend.
INSERT INTO banners (id, title, image_url, link_url, size, position, starts_at, ends_at) VALUES
    ('00000000-0000-4000-9000-000000000005', 'New Year discounts', '/banners/new-year.svg', '/store?sort=discount', 'large', 1, NULL, '2027-01-15 00:00+00'),
    ('00000000-0000-4000-9000-000000000001', 'Elden Ring', 'https://cdn.cloudflare.steamstatic.com/steam/apps/1245620/library_hero.jpg', '/product/elden-ring-steam-global', 'large', 1, '2027-01-15 00:00+00', NULL),
    ('00000000-0000-4000-9000-000000000004', 'New promocodes!', '/banners/promocodes.svg', 'https://github.com/killerquinn', 'small', 2, NULL, NULL),
    ('00000000-0000-4000-9000-000000000002', 'Cyberpunk 2077', 'https://cdn.cloudflare.steamstatic.com/steam/apps/1091500/library_hero.jpg', '/store?q=cyberpunk', 'small', 3, NULL, NULL),
    ('00000000-0000-4000-9000-000000000003', 'Xbox games', 'https://cdn.cloudflare.steamstatic.com/steam/apps/1174180/library_hero.jpg', '/store?platform=xbox', 'small', 4, NULL, NULL)
ON CONFLICT (id) DO UPDATE SET
    title = EXCLUDED.title, image_url = EXCLUDED.image_url, link_url = EXCLUDED.link_url, size = EXCLUDED.size,
    position = EXCLUDED.position, starts_at = EXCLUDED.starts_at, ends_at = EXCLUDED.ends_at;
