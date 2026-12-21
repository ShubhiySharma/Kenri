-- Allow master_admin to approve or return submitted proposals (including their own)
-- while preserving independent-review enforcement for reviewer, moderator, and admin roles.
create or replace function public.workspace_transition(proposal uuid, expected_version integer, action_input text, note_input text default '')
returns public.workspace_proposals
language plpgsql security definer set search_path = ''
as $$
declare
  actor uuid := (select auth.uid());
  actor_actual_role text;
  actor_role text;
  item public.workspace_proposals;
  next_status text;
  review_note text := coalesce(btrim(note_input), '');
begin
  select role, case role when 'master_admin' then 'admin' when 'user' then null else role end
    into actor_actual_role, actor_role from public.workspace_members where id = actor for share;
  if actor_role is null then raise exception 'Join the workspace first'; end if;
  if char_length(review_note) > 1000 then raise exception 'The note is too long'; end if;

  select * into item from public.workspace_proposals where id = proposal for update;
  if not found or item.version is distinct from expected_version then
    raise exception 'Proposal unavailable or version changed';
  end if;

  case action_input
    when 'submit' then
      if item.author_id is distinct from actor or item.status not in ('draft', 'changes_requested') then
        raise exception 'Only the owner can submit a draft or a returned proposal';
      end if;
      next_status := 'submitted';
    when 'approve', 'request_changes' then
      if actor_role not in ('moderator', 'reviewer', 'admin')
        or (item.author_id = actor and actor_actual_role <> 'master_admin')
        or (item.status <> 'submitted' and not (item.status = 'approved' and action_input = 'request_changes')) then
        raise exception 'An independent reviewer or moderator must review a submission';
      end if;
      if char_length(review_note) < 10 then raise exception 'Add a review note of at least 10 characters'; end if;
      next_status := case when action_input = 'approve' then 'approved' else 'changes_requested' end;
    when 'publish' then
      if actor_role <> 'admin' or item.status <> 'approved' then raise exception 'Only an admin can publish an approved proposal'; end if;
      insert into public.workspace_live_programs (id, slug, title, region, category, authority, description, source, questions_spec, rulepack_spec)
      values (item.id, item.slug, item.title, item.region, item.category, item.authority, item.description, item.source, item.questions_spec, item.rulepack_spec);
      next_status := 'published';
    when 'withdraw' then
      if actor_role not in ('moderator', 'admin') or item.status <> 'published' then
        raise exception 'Only a moderator or admin can withdraw a published listing';
      end if;
      if char_length(review_note) < 10 then raise exception 'Add a withdrawal reason of at least 10 characters'; end if;
      delete from public.workspace_live_programs where id = item.id;
      next_status := 'withdrawn';
    else raise exception 'Unknown workflow action';
  end case;

  update public.workspace_proposals
    set status = next_status, updated_at = now(), version = version + 1
    where id = proposal returning * into item;
  insert into public.workspace_events (proposal_id, actor_id, action, note) values (item.id, actor, action_input, review_note);
  return item;
end $$;
