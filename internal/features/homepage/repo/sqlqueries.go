package repo

const listBannersQuery = `
SELECT id, title, image_url, link_url, size
FROM banners
WHERE (starts_at IS NULL OR starts_at <= now())
  AND (ends_at IS NULL OR ends_at > now())
ORDER BY position, id`
