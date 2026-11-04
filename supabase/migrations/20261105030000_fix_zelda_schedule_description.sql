-- Zelda Wind Waker v1: the schedule's description said "Zelda Wind Walker",
-- and it's what `wallpy show` prints. Use the description the site already
-- shows for this version, so the CLI and the gallery agree.
update public.pack_versions v
set schedule = jsonb_set(v.schedule, '{description}', to_jsonb(v.description))
from public.packs p
where p.id = v.pack_id
  and p.slug = 'zelda-wind-waker'
  and v.number = 1
  and v.schedule->>'description' = 'A really cool wallpack from Zelda Wind Walker';
