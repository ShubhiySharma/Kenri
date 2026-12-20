begin;

insert into auth.users(id) values
  ('10000000-0000-4000-8000-000000000001'),
  ('10000000-0000-4000-8000-000000000002'),
  ('10000000-0000-4000-8000-000000000003'),
  ('10000000-0000-4000-8000-000000000004');
insert into public.workspace_members(id,display_name,role) values
  ('10000000-0000-4000-8000-000000000002','Reviewer','reviewer'),
  ('10000000-0000-4000-8000-000000000003','Administrator','admin'),
  ('10000000-0000-4000-8000-000000000004','Master administrator','master_admin');

do $$
declare batch jsonb := '[
  {"source":"https://www.gov.uk/test-benefit","title":"Synthetic staged program","category":"Test","description":"Synthetic staging fixture for review."},
  {"source":"https://example.ca/benefits/child","title":"Synthetic global program","category":"Family","description":"Synthetic global HTTPS staging fixture.","region":"Canada","authority":"Service Canada","jurisdiction":"Canada"},
  {"source":"http://insecure.example.org/program","title":"Synthetic insecure program","category":"Test","description":"Synthetic non-HTTPS source must be ignored.","region":"Canada","authority":"Example","jurisdiction":"Canada"},
  {"source":"https://example.org/missing-region","title":"Synthetic missing region","category":"Test","description":"Synthetic global row without required metadata.","authority":"Example","jurisdiction":"Global"}
]';
begin
  if public.workspace_import_batch(batch) <> 2 or public.workspace_import_batch(batch) <> 0 then
    raise exception 'Import retries created additional changes';
  end if;
  if not exists (select 1 from public.workspace_imports
      where source = 'https://www.gov.uk/test-benefit'
        and region = 'United Kingdom' and authority = 'GOV.UK' and jurisdiction = 'United Kingdom') then
    raise exception 'Legacy GOV.UK import defaults were not applied';
  end if;
  if not exists (select 1 from public.workspace_imports
      where source = 'https://example.ca/benefits/child'
        and region = 'Canada' and authority = 'Service Canada' and jurisdiction = 'Canada') then
    raise exception 'Global HTTPS import metadata was not stored';
  end if;
  if exists (select 1 from public.workspace_imports
      where source in ('http://insecure.example.org/program', 'https://example.org/missing-region')) then
    raise exception 'Invalid import rows were accepted';
  end if;
end $$;

do $$
begin
  if public.workspace_import_batch('[
    {"source":" https://www.gov.uk/padded-source ","title":"Padded source","category":"Test","description":"Padded source must be ignored."},
    {"source":"https://www.gov.uk/padded-source","title":"Unpadded source","category":"Test","description":"Unpadded source must be accepted."}
  ]') <> 1 then
    raise exception 'Padded and unpadded sources were not handled independently';
  end if;
  if not exists (
    select 1 from public.workspace_imports
    where source = 'https://www.gov.uk/padded-source'
      and title = 'Unpadded source'
  ) then
    raise exception 'Unpadded source was not accepted';
  end if;
  if exists (
    select 1 from public.workspace_imports
    where source = ' https://www.gov.uk/padded-source '
  ) then
    raise exception 'Padded source was accepted';
  end if;

  if public.workspace_import_batch('[
    {"source":"https://www.gov.uk/trailing/","title":"Trailing slash","category":"Test","description":"Trailing slash source must be ignored."},
    {"source":"https://www.gov.uk/trailing/?q=1","title":"Trailing slash query","category":"Test","description":"Trailing slash before query must be ignored."}
  ]') <> 0 then
    raise exception 'Trailing-slash sources were accepted';
  end if;
  if exists (
    select 1 from public.workspace_imports
    where source like 'https://www.gov.uk/trailing%'
  ) then
    raise exception 'Trailing-slash source was stored';
  end if;

  delete from public.workspace_imports where source = 'https://www.gov.uk/padded-source';
end $$;

do $$
declare event_id bigint;
begin
  insert into public.workspace_events (actor_id, subject_id, action, note)
  values ('10000000-0000-4000-8000-000000000002', '10000000-0000-4000-8000-000000000002', 'identity_probe', 'original audit row');
  select id into event_id from public.workspace_events where action = 'identity_probe';
  begin
    update public.workspace_events set actor_id = null where id = event_id;
    raise sqlstate 'P0004' using message = 'Actor identity clearing was accepted';
  exception when raise_exception then null;
  end;
  begin
    update public.workspace_events set subject_id = null where id = event_id;
    raise sqlstate 'P0004' using message = 'Subject identity clearing was accepted';
  exception when raise_exception then null;
  end;
  if (select actor_id from public.workspace_events where id = event_id)
       is distinct from '10000000-0000-4000-8000-000000000002'::uuid
     or (select subject_id from public.workspace_events where id = event_id)
       is distinct from '10000000-0000-4000-8000-000000000002'::uuid then
    raise exception 'Workspace event identity was changed';
  end if;
end $$;

insert into public.workspace_events (actor_id, action, note)
values ('10000000-0000-4000-8000-000000000002', 'immutability_probe', 'original audit row');

do $$
declare event_id bigint;
begin
  select id into event_id from public.workspace_events where action = 'immutability_probe';
  begin
    update public.workspace_events set note = 'changed' where id = event_id;
    raise sqlstate 'P0004' using message = 'Workspace event update was accepted';
  exception when raise_exception then null;
  end;
  if (select note from public.workspace_events where id = event_id) <> 'original audit row' then
    raise exception 'Workspace event was modified';
  end if;
  begin
    delete from public.workspace_events where id = event_id;
    raise sqlstate 'P0004' using message = 'Workspace event delete was accepted';
  exception when raise_exception then null;
  end;
  begin
    truncate public.workspace_events;
    raise sqlstate 'P0004' using message = 'Workspace event truncate was accepted';
  exception when raise_exception then null;
  end;
  if not exists (select 1 from public.workspace_events where id = event_id) then
    raise exception 'Workspace event was removed';
  end if;
end $$;

do $$
declare spec_id uuid := '20000000-0000-4000-8000-000000000099';
begin
  begin
    insert into public.workspace_proposals
      (author_id, slug, title, region, category, authority, description, source, evidence)
    values ('10000000-0000-4000-8000-000000000002', 'Invalid Slug!', 'Synthetic invalid slug',
      'Canada', 'Housing', 'Test Authority', 'Synthetic invalid slug proposal fixture.',
      'https://example.gov/invalid-slug', 'Synthetic official source evidence.');
    raise sqlstate 'P0004' using message = 'Invalid slug was accepted';
  exception when check_violation then null;
  end;
  begin
    insert into public.workspace_proposals
      (author_id, slug, title, region, category, authority, description, source, evidence, questions_spec)
    values ('10000000-0000-4000-8000-000000000002', 'valid-slug', 'Synthetic invalid questions',
      'Canada', 'Housing', 'Test Authority', 'Synthetic invalid questions spec fixture.',
      'https://example.gov/invalid-questions', 'Synthetic official source evidence.', '[]'::jsonb);
    raise sqlstate 'P0004' using message = 'Array questions_spec was accepted';
  exception when check_violation then null;
  end;
  begin
    insert into public.workspace_proposals
      (author_id, slug, title, region, category, authority, description, source, evidence, questions_spec)
    values ('10000000-0000-4000-8000-000000000002', 'valid-slug', 'Synthetic malformed questions',
      'Canada', 'Housing', 'Test Authority', 'Synthetic malformed questions spec fixture.',
      'https://example.gov/malformed-questions', 'Synthetic official source evidence.',
      '{"age":"not-an-object"}'::jsonb);
    raise sqlstate 'P0004' using message = 'Malformed questions_spec structure was accepted';
  exception when check_violation then null;
  end;
  begin
    insert into public.workspace_proposals
      (author_id, slug, title, region, category, authority, description, source, evidence, questions_spec)
    values ('10000000-0000-4000-8000-000000000002', 'valid-slug', 'Synthetic oversized questions',
      'Canada', 'Housing', 'Test Authority', 'Synthetic oversized questions spec fixture.',
      'https://example.gov/oversized-questions', 'Synthetic official source evidence.',
      jsonb_build_object('q', jsonb_build_object('label', repeat('x', 20000))));
    raise sqlstate 'P0004' using message = 'Oversized questions_spec was accepted';
  exception when check_violation then null;
  end;
  begin
    insert into public.workspace_proposals
      (author_id, slug, title, region, category, authority, description, source, evidence, rulepack_spec)
    values ('10000000-0000-4000-8000-000000000002', 'valid-slug', 'Synthetic invalid rulepack',
      'Canada', 'Housing', 'Test Authority', 'Synthetic invalid rulepack spec fixture.',
      'https://example.gov/invalid-rulepack', 'Synthetic official source evidence.', '[]'::jsonb);
    raise sqlstate 'P0004' using message = 'Array rulepack_spec was accepted';
  exception when check_violation then null;
  end;
  begin
    insert into public.workspace_proposals
      (author_id, slug, title, region, category, authority, description, source, evidence, rulepack_spec)
    values ('10000000-0000-4000-8000-000000000002', 'valid-slug', 'Synthetic malformed rulepack',
      'Canada', 'Housing', 'Test Authority', 'Synthetic malformed rulepack spec fixture.',
      'https://example.gov/malformed-rulepack', 'Synthetic official source evidence.',
      '{"id":123}'::jsonb);
    raise sqlstate 'P0004' using message = 'Malformed rulepack_spec structure was accepted';
  exception when check_violation then null;
  end;
  begin
    insert into public.workspace_proposals
      (author_id, slug, title, region, category, authority, description, source, evidence, rulepack_spec)
    values ('10000000-0000-4000-8000-000000000002', 'valid-slug', 'Synthetic oversized rulepack',
      'Canada', 'Housing', 'Test Authority', 'Synthetic oversized rulepack spec fixture.',
      'https://example.gov/oversized-rulepack', 'Synthetic official source evidence.',
      jsonb_build_object('id', 'valid.test', 'payload', repeat('x', 70000)));
    raise sqlstate 'P0004' using message = 'Oversized rulepack_spec was accepted';
  exception when check_violation then null;
  end;

  insert into public.workspace_proposals
    (id, author_id, slug, title, region, category, authority, description, source, evidence,
     questions_spec, rulepack_spec)
  values (spec_id, '10000000-0000-4000-8000-000000000002', 'valid-slug-1', 'Synthetic valid specs',
    'Canada', 'Housing', 'Test Authority', 'Synthetic valid spec fixture.',
    'https://example.gov/valid-spec', 'Synthetic official source evidence.',
    '{"age":{"label":"Your age"}}'::jsonb, '{"id":"valid.test","criteria":[]}'::jsonb);
  begin
    insert into public.workspace_live_programs (id, slug, title, region, category, authority, description, source)
    values (spec_id, 'Invalid Slug!', 'Synthetic live invalid slug', 'Canada', 'Housing',
      'Test Authority', 'Synthetic live invalid slug fixture.', 'https://example.gov/valid-spec');
    raise sqlstate 'P0004' using message = 'Invalid live slug was accepted';
  exception when check_violation then null;
  end;
  insert into public.workspace_live_programs (id, slug, title, region, category, authority, description, source,
    questions_spec, rulepack_spec)
  values (spec_id, 'valid-slug-1', 'Synthetic live valid specs', 'Canada', 'Housing',
    'Test Authority', 'Synthetic live valid spec fixture.', 'https://example.gov/valid-spec',
    '{"age":{"label":"Your age"}}'::jsonb, '{"id":"valid.test","criteria":[]}'::jsonb);
  delete from public.workspace_live_programs where id = spec_id;
  delete from public.workspace_proposals where id = spec_id;
end $$;

set local role authenticated;
select set_config('request.jwt.claim.sub','10000000-0000-4000-8000-000000000001',true);

do $$
declare item public.workspace_proposals;
begin
  if (public.workspace_join()).role is distinct from 'user' then raise exception 'Unexpected default role'; end if;
  if (select count(*) from public.workspace_members) <> 1 then raise exception 'Contributor can see other member records'; end if;
  if (public.workspace_update_profile(' Guide Reader ')).display_name is distinct from 'Guide Reader' then raise exception 'Profile name was not saved'; end if;
  insert into public.workspace_saved_programs(program_key) values ('tv-licence'), ('canada-dental');
  insert into public.workspace_saved_programs(program_key) values ('tv-licence') on conflict (member_id, program_key) do nothing;
  if (select count(*) from public.workspace_saved_programs) <> 2 then raise exception 'Duplicate bookmark created'; end if;
  begin
    insert into public.workspace_saved_programs(member_id, program_key)
    values ('10000000-0000-4000-8000-000000000002', 'tv-licence');
    raise sqlstate 'P0004' using message = 'Contributor wrote another member bookmark';
  exception when insufficient_privilege then null;
  end;
  if exists (select 1 from public.workspace_imports) then raise exception 'A reader can see the editorial import queue'; end if;
  begin
    perform public.workspace_claim_import('https://www.gov.uk/test-benefit');
    raise sqlstate 'P0004' using message = 'A reader can draft without opting into contribution';
  exception when raise_exception then null;
  end;
  if (public.workspace_start_contributing()).role is distinct from 'contributor' then raise exception 'Could not opt into contribution'; end if;
  if (public.workspace_start_contributing()).role is distinct from 'contributor' then raise exception 'Opt-in retry did not preserve role'; end if;
  item := public.workspace_claim_import('https://www.gov.uk/test-benefit');
  if item.status is distinct from 'draft' or item.region <> 'United Kingdom' or item.authority <> 'GOV.UK' then
    raise exception 'GOV.UK claim did not use imported metadata';
  end if;
  item := public.workspace_claim_import('https://example.ca/benefits/child');
  if item.status is distinct from 'draft' or item.region <> 'Canada' or item.authority <> 'Service Canada' then
    raise exception 'Global claim did not use imported metadata';
  end if;
  if (select count(*) from public.workspace_imports) <> 0 then raise exception 'Claiming did not remove staged imports'; end if;
  begin
    perform public.workspace_claim_import('https://www.gov.uk/test-benefit');
    raise sqlstate 'P0004' using message = 'Duplicate claim accepted';
  exception when raise_exception then null;
  end;
  begin
    update public.workspace_members set role = 'admin' where id = auth.uid();
    raise exception 'Contributor has direct write access';
  exception when insufficient_privilege then null;
  end;
  item := public.workspace_save(null, null, 'Synthetic housing guide', 'Canada', 'Housing', 'Test Authority',
    'This is a synthetic catalog entry.', 'https://example.gov/test/?path=/eligibility/#section/', 'Synthetic official source evidence.');
  if item.source <> 'https://example.gov/test?path=/eligibility/#section/' then raise exception 'Create changed query or fragment'; end if;
  perform set_config('test.proposal', item.id::text, true);

  begin
    perform public.workspace_transition(item.id, item.version, 'publish', '');
    raise sqlstate 'P0004' using message = 'Contributor published a draft';
  exception when raise_exception then null;
  end;
  item := public.workspace_transition(item.id, item.version, 'submit', '');
  if item.status <> 'submitted' or item.version <> 2 then raise exception 'Submission did not advance'; end if;
end $$;

select set_config('request.jwt.claim.sub','10000000-0000-4000-8000-000000000002',true);
do $$
declare item public.workspace_proposals;
begin
  if exists (select 1 from public.workspace_saved_programs) then raise exception 'Reviewer saw another member bookmark'; end if;
  delete from public.workspace_saved_programs where program_key = 'tv-licence';
  if found then raise exception 'Reviewer removed another member bookmark'; end if;
  if exists (select 1 from public.workspace_queue_counts() where status = 'draft') then
    raise exception 'Reviewer can count another member private drafts';
  end if;
  item := public.workspace_save(null, null, 'Synthetic duplicate guide', 'Canada', 'Housing', 'Test Authority',
    'This is a synthetic duplicate source.', 'https://example.gov/test', 'Synthetic duplicate official source evidence.');
  item := public.workspace_transition(item.id, item.version, 'submit', '');
  perform set_config('test.duplicate', item.id::text, true);
  begin
    perform public.workspace_transition(item.id, item.version, 'approve', 'Technical eligibility details verified');
    raise sqlstate 'P0004' using message = 'Reviewer approved their own submission';
  exception when raise_exception then null;
  end;
  item := public.workspace_transition(current_setting('test.proposal')::uuid, 2, 'request_changes', 'Improve source and coverage note.');
  if item.status <> 'changes_requested' then raise exception 'Reviewer could not return a proposal'; end if;
end $$;

select set_config('request.jwt.claim.sub','10000000-0000-4000-8000-000000000001',true);
do $$
declare item public.workspace_proposals;
begin
  item := public.workspace_save(current_setting('test.proposal')::uuid, 3, 'Synthetic housing guide revised', 'Canada', 'Housing',
    'Test Authority', 'This is a synthetic catalog entry.', 'https://example.gov/test?path=/eligibility/', 'Revised synthetic source evidence.');
  if item.source <> 'https://example.gov/test?path=/eligibility/' then raise exception 'Update changed query value'; end if;
  item := public.workspace_save(item.id, item.version, 'Synthetic housing guide revised', 'Canada', 'Housing',
    'Test Authority', 'This is a synthetic catalog entry.', 'https://example.gov/test/', 'Revised synthetic source evidence.');
  item := public.workspace_transition(item.id, item.version, 'submit', '');
  if item.version <> 6 or item.source <> 'https://example.gov/test' then raise exception 'Resubmit or source normalization failed'; end if;
end $$;

select set_config('request.jwt.claim.sub','10000000-0000-4000-8000-000000000002',true);
do $$
declare item public.workspace_proposals;
begin
  item := public.workspace_transition(current_setting('test.proposal')::uuid, 6, 'approve', 'Reviewed the synthetic source.');
  if item.status <> 'approved' then raise exception 'Independent approval failed'; end if;
  begin
    perform public.workspace_transition(item.id, item.version, 'publish', '');
    raise sqlstate 'P0004' using message = 'Reviewer published without admin permissions';
  exception when raise_exception then null;
  end;
end $$;

select set_config('request.jwt.claim.sub','10000000-0000-4000-8000-000000000003',true);
do $$
declare item public.workspace_proposals;
  duplicate public.workspace_proposals;
begin
  begin
    perform public.workspace_transition(current_setting('test.proposal')::uuid, 6, 'publish', '');
    raise sqlstate 'P0004' using message = 'A stale request succeeded';
  exception when raise_exception then null;
  end;
  if exists (select 1 from public.workspace_live_programs)
    or exists (select 1 from public.workspace_events where action = 'publish') then
    raise exception 'Stale publish created a public listing or event';
  end if;
  item := public.workspace_transition(current_setting('test.proposal')::uuid, 7, 'publish', '');
  if item.status <> 'published' then raise exception 'Admin publish failed'; end if;
  duplicate := public.workspace_transition(current_setting('test.duplicate')::uuid, 2, 'approve', 'Reviewed the duplicate source.');
  begin
    perform public.workspace_transition(duplicate.id, duplicate.version, 'publish', '');
    raise sqlstate 'P0004' using message = 'A duplicate source was published';
  exception when unique_violation then null;
  end;
  duplicate := public.workspace_transition(duplicate.id, duplicate.version, 'request_changes', 'Correct the source before publishing.');
  if duplicate.status <> 'changes_requested' or (select count(*) from public.workspace_live_programs where id = item.id) <> 1 then
    raise exception 'Duplicate could not be returned without affecting the live listing';
  end if;
  begin
    perform public.workspace_set_role(auth.uid(), 'contributor');
    raise sqlstate 'P0004' using message = 'Admin removed own access';
  exception when raise_exception then null;
  end;
  perform public.workspace_set_role('10000000-0000-4000-8000-000000000001', 'reviewer');
  if exists (select 1 from public.workspace_events where action = 'role_change') then
    raise exception 'Ordinary admin could read master admin audit history';
  end if;
  if exists (select 1 from public.workspace_saved_programs) then raise exception 'Admin saw another member bookmark'; end if;
  begin
    perform public.workspace_set_role('10000000-0000-4000-8000-000000000001', 'admin');
    raise sqlstate 'P0004' using message = 'Admin granted administrator access';
  exception when raise_exception then null;
  end;
  begin
    perform public.workspace_set_role('10000000-0000-4000-8000-000000000004', 'contributor');
    raise sqlstate 'P0004' using message = 'Admin removed master administrator access';
  exception when raise_exception then null;
  end;
  if (select count(*) from public.workspace_events where proposal_id = item.id) <> 5 then
    raise exception 'Expected a durable audit record for each transition';
  end if;
end $$;

set local role anon;
do $$
begin
  if (select count(*) from public.workspace_live_programs) <> 1 then raise exception 'Approved publication is not public'; end if;
  begin
    perform 1 from public.workspace_proposals;
    raise exception 'Anonymous user can read submissions';
  exception when insufficient_privilege then null;
  end;
  begin
    perform 1 from public.workspace_saved_programs;
    raise exception 'Anonymous user can read bookmarks';
  exception when insufficient_privilege then null;
  end;
end $$;

set local role authenticated;
select set_config('request.jwt.claim.sub','10000000-0000-4000-8000-000000000004',true);
do $$
begin
  if (public.workspace_join()).role <> 'master_admin' then raise exception 'Master admin role was normalized in the profile'; end if;
  if exists (select 1 from public.workspace_saved_programs) then raise exception 'Master admin saw another member bookmark'; end if;
  perform public.workspace_set_role('10000000-0000-4000-8000-000000000001', 'admin');
  if not exists (select 1 from public.workspace_events where actor_id = auth.uid() and action = 'role_change' and note = 'reviewer → admin') then
    raise exception 'Elevated role change was not audited';
  end if;
  begin
    perform public.workspace_set_role(auth.uid(), 'admin');
    raise sqlstate 'P0004' using message = 'Master admin could change their own role';
  exception when raise_exception then null;
  end;
  perform public.workspace_transition(current_setting('test.proposal')::uuid, 8, 'withdraw', 'Synthetic correction after publication.');
  perform public.workspace_set_role('10000000-0000-4000-8000-000000000002', 'moderator');
  if (public.workspace_bulk_submit('[{"title":"Synthetic bulk scheme","region":"United Kingdom","category":"Housing","authority":"Test Council","description":"Synthetic bulk submission for moderator test.","source":"https://example.gov/bulk-test","evidence":"Synthetic official guidance link for review."}]'::jsonb, true)) <> 1 then
    raise exception 'Bulk submit did not create 1 proposal';
  end if;
end $$;
select set_config('request.jwt.claim.sub','10000000-0000-4000-8000-000000000002',true);
do $$
declare bulk_id uuid;
begin
  select id into bulk_id from public.workspace_proposals where title = 'Synthetic bulk scheme';
  if (public.workspace_transition(bulk_id, 1, 'approve', 'Moderator verified synthetic source.')).status is distinct from 'approved' then
    raise exception 'Moderator could not approve submitted proposal';
  end if;
end $$;
select set_config('request.jwt.claim.sub','10000000-0000-4000-8000-000000000001',true);
do $$
begin
  if (select count(*) from public.workspace_saved_programs) <> 2 then raise exception 'Bookmarks were lost when the owner changed roles'; end if;
  delete from public.workspace_saved_programs where program_key = 'tv-licence';
  if (select count(*) from public.workspace_saved_programs) <> 1 then raise exception 'Owner could not remove a bookmark'; end if;
end $$;
set local role anon;
do $$
begin
  if exists (select 1 from public.workspace_live_programs) then raise exception 'Withdrawn material is still public'; end if;
end $$;
reset role;

do $$
declare
  first_id uuid := '21000000-0000-4000-8000-000000000001';
  second_id uuid := '21000000-0000-4000-8000-000000000002';
  full_result jsonb;
  partial_time_result jsonb;
  partial_id_result jsonb;
begin
  insert into public.workspace_proposals
    (id, author_id, slug, title, region, category, authority, description, source, evidence, status)
  values
    (first_id, '10000000-0000-4000-8000-000000000002', 'cursor-test-one', 'Cursor test one',
      'Canada', 'Housing', 'Test Authority', 'Synthetic cursor pagination fixture one.',
      'https://example.gov/cursor-test-one', 'Synthetic official source evidence.', 'published'),
    (second_id, '10000000-0000-4000-8000-000000000002', 'cursor-test-two', 'Cursor test two',
      'Canada', 'Housing', 'Test Authority', 'Synthetic cursor pagination fixture two.',
      'https://example.gov/cursor-test-two', 'Synthetic official source evidence.', 'published');
  insert into public.workspace_live_programs
    (id, slug, title, region, category, authority, description, source, published_at)
  values
    (first_id, 'cursor-test-one', 'Cursor test one', 'Canada', 'Housing', 'Test Authority',
      'Synthetic cursor pagination fixture one.', 'https://example.gov/cursor-test-one', '2026-12-08T00:00:00Z'),
    (second_id, 'cursor-test-two', 'Cursor test two', 'Canada', 'Housing', 'Test Authority',
      'Synthetic cursor pagination fixture two.', 'https://example.gov/cursor-test-two', '2026-12-08T00:00:00Z');

  full_result := public.search_live_programs();
  partial_time_result := public.search_live_programs(
    cursor_published_at => '2026-12-08T00:00:00Z');
  partial_id_result := public.search_live_programs(cursor_id => first_id);
  if full_result ->> 'total_count' is distinct from '2'
     or jsonb_array_length(full_result -> 'programs') <> 2 then
    raise exception 'Cursor fixture was not searchable';
  end if;
  if partial_time_result is distinct from full_result
     or partial_id_result is distinct from full_result then
    raise exception 'Partial cursor did not fall back to the first page';
  end if;

  delete from public.workspace_live_programs where id in (first_id, second_id);
  delete from public.workspace_proposals where id in (first_id, second_id);
end $$;

delete from auth.users where id = '10000000-0000-4000-8000-000000000001';
do $$
begin
  if not exists (select 1 from public.workspace_proposals where id = current_setting('test.proposal')::uuid and author_id is null)
    or not exists (select 1 from public.workspace_events where action = 'role_change' and actor_id is null and subject_id is null)
    or not exists (select 1 from public.workspace_events where action = 'submit' and actor_id is null and proposal_id = current_setting('test.proposal')::uuid)
    or exists (select 1 from public.workspace_saved_programs where member_id = '10000000-0000-4000-8000-000000000001') then
    raise exception 'Auth deletion failed to detach editorial identities and remove bookmarks';
  end if;
end $$;
rollback;
