\set ON_ERROR_STOP 1
\set QUIET 1
CREATE SCHEMA t;
-- helper: chạy một câu lệnh phải lỗi
CREATE FUNCTION t.must_fail(q text, want text) RETURNS text LANGUAGE plpgsql AS $$
BEGIN EXECUTE q; RAISE EXCEPTION 'KHONG LOI: %', q USING ERRCODE='XX999';
EXCEPTION WHEN SQLSTATE 'XX999' THEN RAISE;
WHEN OTHERS THEN IF SQLSTATE <> want THEN RAISE EXCEPTION 'loi khac % %: %', SQLSTATE, SQLERRM, q; END IF; RETURN 'ok '||want; END $$;
CREATE FUNCTION t.eq(name text, a anyelement, b anyelement) RETURNS text LANGUAGE plpgsql AS $$
BEGIN IF a IS DISTINCT FROM b THEN RAISE EXCEPTION '% : % <> %', name, a, b; END IF; RETURN 'ok '||name; END $$;
GRANT USAGE ON SCHEMA t TO PUBLIC;
INSERT INTO identity.users(id,email,display_name) VALUES ('00000000-0000-0000-0000-0000000000a1','a@x','A'),('00000000-0000-0000-0000-0000000000b1','b@x','B'),('00000000-0000-0000-0000-0000000000c1','p@x','PH');
CREATE FUNCTION t.seed(o uuid, u uuid) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
 PERFORM set_config('app.org_id', o::text, false);
 INSERT INTO identity.organizations(id,kind,name) VALUES (o,'CENTER','T');
 INSERT INTO identity.branches VALUES (o,o,'MD',true);
 INSERT INTO identity.memberships(organization_id,id,user_id,role) VALUES (o,o,u,'OWNER');
 INSERT INTO learning.students(organization_id,id,home_branch_id,code,full_name) VALUES (o,o,o,'HS1','Em');
 INSERT INTO learning.guardians(organization_id,id,full_name,phone) VALUES (o,o,'PH','09');
 INSERT INTO learning.guardian_links(organization_id,student_id,guardian_id,relation,user_id,access_status) VALUES (o,o,o,'me','00000000-0000-0000-0000-0000000000c1','ACTIVE');
 INSERT INTO learning.subjects VALUES (o,o,'Toan'); INSERT INTO learning.courses VALUES (o,o,o,'T6',24);
 INSERT INTO finance.tuition_policies VALUES (o,o,'goi');
 INSERT INTO finance.tuition_policy_versions(organization_id,id,policy_id,version,method,effective_from,amount,package_sessions) VALUES (o,o,o,1,'PACKAGE','2027-01-01',150000,12);
 INSERT INTO learning.classes(organization_id,id,branch_id,course_id,name) VALUES (o,o,o,o,'6A');
 INSERT INTO learning.enrollments(organization_id,id,class_id,student_id,status,starts_on) VALUES (o,o,o,o,'ACTIVE','2027-01-01');
END $$;
GRANT ALL ON ALL FUNCTIONS IN SCHEMA t TO PUBLIC;
SET ROLE vietedu_app;
\set A '''aaaaaaaa-0000-0000-0000-000000000000'''
\set B '''bbbbbbbb-0000-0000-0000-000000000000'''
SELECT t.seed(:B,'00000000-0000-0000-0000-0000000000b1');
SELECT t.seed(:A,'00000000-0000-0000-0000-0000000000a1');
-- ORG-01
SELECT t.eq('ORG-01 chi thay 1 hoc sinh', (SELECT count(*) FROM learning.students), 1::bigint);
SELECT t.must_fail('INSERT INTO identity.branches(organization_id,name) VALUES ('||quote_literal(:B)||',''x'')','42501');
SELECT t.must_fail('INSERT INTO learning.classes(organization_id,branch_id,course_id,name) VALUES ('||quote_literal(:A)||','||quote_literal(:B)||','||quote_literal(:A)||',''x'')','23503');
UPDATE learning.students SET full_name='hack' WHERE organization_id=:B;
SET app.org_id='';
SELECT t.eq('khong dat to chuc thi khong thay gi', (SELECT count(*) FROM learning.students), 0::bigint);
SET app.user_id='00000000-0000-0000-0000-0000000000c1';
SELECT t.eq('PAR-02 phu huynh thay hai to chuc', (SELECT count(*) FROM identity.organizations), 2::bigint);
SET app.user_id=''; SET app.org_id='bbbbbbbb-0000-0000-0000-000000000000';
SELECT t.eq('B khong bi sua', (SELECT full_name FROM learning.students), 'Em');
SET app.org_id='aaaaaaaa-0000-0000-0000-000000000000';
-- PKG: goi 12, 5 co mat 1 muon 1 phep 1 khong phep
INSERT INTO finance.session_packages(organization_id,id,enrollment_id,seq,policy_version_id,sessions,unit_price) VALUES (:A,:A,:A,1,:A,12,150000);
INSERT INTO finance.receivables(organization_id,branch_id,student_id,enrollment_id,package_id,kind,source_key,original_amount,calculation,status) VALUES (:A,:A,:A,:A,:A,'PACKAGE','package:1',12*150000,'{}','OPEN');
SELECT t.must_fail('INSERT INTO finance.receivables(organization_id,branch_id,student_id,kind,source_key,original_amount,calculation) VALUES ('||quote_literal(:A)||','||quote_literal(:A)||','||quote_literal(:A)||',''PACKAGE'',''package:1'',1,''{}'')','23505');
INSERT INTO finance.session_ledger_entries(organization_id,enrollment_id,package_id,delta,kind,source_key) VALUES (:A,:A,:A,12,'PURCHASE','purchase:1');
INSERT INTO learning.class_sessions(organization_id,branch_id,class_id,planned_date,starts_at,ends_at) SELECT :A,:A,:A,d,d,d+interval '90 min' FROM generate_series('2027-01-01'::timestamptz,'2027-01-08','1 day') d;
INSERT INTO learning.attendance_records(organization_id,session_id,student_id,enrollment_id,status)
 SELECT :A,id,:A,:A,(ARRAY['PRESENT','PRESENT','PRESENT','PRESENT','PRESENT','LATE','EXCUSED','ABSENT'])[row_number() over (order by starts_at)] FROM learning.class_sessions;
INSERT INTO finance.session_ledger_entries(organization_id,enrollment_id,package_id,delta,kind,attendance_id,source_key) SELECT :A,:A,:A,-1,'ATTEND',id,'attend:'||id||':v1' FROM learning.attendance_records WHERE status IN ('PRESENT','LATE');
SELECT t.eq('PKG-01', (SELECT sum(delta) FROM finance.session_ledger_entries), 6::bigint);
INSERT INTO finance.session_ledger_entries(organization_id,enrollment_id,package_id,delta,kind,attendance_id,source_key) SELECT :A,:A,:A,1,'REVERSE',id,'reverse:'||id||':v2' FROM learning.attendance_records WHERE status='LATE' ON CONFLICT DO NOTHING;
INSERT INTO finance.session_ledger_entries(organization_id,enrollment_id,package_id,delta,kind,attendance_id,source_key) SELECT :A,:A,:A,1,'REVERSE',id,'reverse:'||id||':v2' FROM learning.attendance_records WHERE status='LATE' ON CONFLICT DO NOTHING;
SELECT t.eq('PKG-02', (SELECT sum(delta) FROM finance.session_ledger_entries), 7::bigint);
SELECT t.eq('PKG-03', (SELECT sum(l.delta)*max(p.unit_price) FROM finance.session_ledger_entries l JOIN finance.session_packages p ON p.id=l.package_id), 1050000::bigint);
-- PKG-04: rut het roi vuot 1, mua goi moi, bu no
INSERT INTO finance.session_ledger_entries(organization_id,enrollment_id,package_id,delta,kind,source_key) VALUES (:A,:A,:A,-7,'TRANSFER','x'),(:A,:A,NULL,-1,'TRANSFER','vuot');
INSERT INTO finance.session_packages(organization_id,id,enrollment_id,seq,policy_version_id,sessions,unit_price) VALUES (:A,'aaaaaaaa-0000-0000-0000-000000000002',:A,2,:A,12,150000);
INSERT INTO finance.session_ledger_entries(organization_id,enrollment_id,package_id,delta,kind,source_key) VALUES (:A,:A,'aaaaaaaa-0000-0000-0000-000000000002',12,'PURCHASE','p2'),(:A,:A,NULL,1,'SETTLE_DEBT','s2a'),(:A,:A,'aaaaaaaa-0000-0000-0000-000000000002',-1,'SETTLE_DEBT','s2b');
SELECT t.eq('PKG-04 theo goi', (SELECT sum(delta) FROM finance.session_ledger_entries WHERE package_id='aaaaaaaa-0000-0000-0000-000000000002'), 11::bigint);
SELECT t.eq('PKG-04 theo ghi danh', (SELECT sum(delta) FROM finance.session_ledger_entries), 11::bigint);
-- PAY-05/07
INSERT INTO finance.receivables(organization_id,id,branch_id,student_id,kind,source_key,original_amount,calculation,status) VALUES (:A,:A,:A,:A,'OTHER','k',500000,'{}','OPEN');
BEGIN;
INSERT INTO finance.payments(organization_id,id,branch_id,student_id,method,amount,status,recorded_by,confirmed_by,confirmed_at) VALUES (:A,:A,:A,:A,'BANK_TRANSFER',600000,'CONFIRMED','00000000-0000-0000-0000-0000000000a1','00000000-0000-0000-0000-0000000000a1',now());
INSERT INTO finance.payment_allocations(organization_id,id,receivable_id,payment_id,amount,created_by) VALUES (:A,:A,:A,:A,500000,'00000000-0000-0000-0000-0000000000a1');
INSERT INTO finance.student_credit_entries(organization_id,student_id,delta,kind,payment_id,source_key) VALUES (:A,:A,100000,'OVERPAYMENT',:A,'over');
UPDATE finance.receivables SET paid_amount=500000,status='PAID' WHERE id=:A;
COMMIT;
SELECT t.eq('PAY-05 con no 0', (SELECT balance FROM finance.receivables WHERE id=:A), 0::bigint);
SELECT t.must_fail('UPDATE finance.receivables SET paid_amount=600000','23514');
-- dong dao phai khop dong goc: so tien, khoan phai thu, nguon tien
SELECT t.must_fail(format('INSERT INTO finance.payment_allocations(organization_id,receivable_id,payment_id,credit_entry_id,amount,reverses_id,created_by) VALUES (%L,%L,%L,%L,%s,%L,''00000000-0000-0000-0000-0000000000a1'')',:A,x.receivable,x.payment,x.credit,x.amount,:A),'23503')
 FROM (SELECT id AS other FROM finance.receivables WHERE source_key='package:1') o, (SELECT id AS entry FROM finance.student_credit_entries) c,
 LATERAL (VALUES (:A::uuid,:A::uuid,NULL::uuid,-900000),(o.other,:A,NULL,-500000),(:A,NULL,c.entry,-500000)) x(receivable,payment,credit,amount);
INSERT INTO finance.payment_allocations(organization_id,receivable_id,payment_id,amount,reverses_id,created_by) VALUES (:A,:A,:A,-500000,:A,'00000000-0000-0000-0000-0000000000a1');
SELECT t.eq('doi chieu bat duoc lech', (SELECT count(*) FROM finance.receivable_mismatches), 1::bigint);
UPDATE finance.receivables SET paid_amount=0,status='OPEN' WHERE id=:A;
SELECT t.eq('PAY-07 mo lai no', (SELECT balance FROM finance.receivables WHERE id=:A), 500000::bigint);
SELECT t.eq('doi chieu sach', (SELECT count(*) FROM finance.receivable_mismatches), 0::bigint);
SELECT t.must_fail('INSERT INTO finance.payment_allocations(organization_id,receivable_id,payment_id,amount,reverses_id,created_by) SELECT organization_id,receivable_id,payment_id,amount,reverses_id,created_by FROM finance.payment_allocations WHERE amount<0','23505');
-- hoan mot phan hai lan: moi lan dao tron roi phan bo lai phan con giu
INSERT INTO finance.payment_allocations(organization_id,id,receivable_id,payment_id,amount,created_by) VALUES (:A,'aaaaaaaa-0000-0000-0000-000000000003',:A,:A,400000,'00000000-0000-0000-0000-0000000000a1');
INSERT INTO finance.payment_allocations(organization_id,receivable_id,payment_id,amount,reverses_id,created_by) VALUES (:A,:A,:A,-400000,'aaaaaaaa-0000-0000-0000-000000000003','00000000-0000-0000-0000-0000000000a1'),(:A,:A,:A,300000,NULL,'00000000-0000-0000-0000-0000000000a1');
UPDATE finance.receivables SET paid_amount=300000,status='PARTIALLY_PAID' WHERE id=:A;
SELECT t.eq('hoan hai lan, doi chieu sach', (SELECT count(*) FROM finance.receivable_mismatches), 0::bigint);
INSERT INTO finance.refunds(organization_id,student_id,payment_id,amount,method,reason,approved_by) VALUES (:A,:A,:A,100000,'CASH','x','00000000-0000-0000-0000-0000000000a1'),(:A,:A,:A,100000,'CASH','x','00000000-0000-0000-0000-0000000000a1');
SELECT t.eq('doi chieu bat duoc hoan tien lech', (SELECT count(*) FROM finance.payment_mismatches), 1::bigint);
SELECT t.must_fail('UPDATE finance.payments SET status=''REFUNDED''','23514');
SELECT t.must_fail('UPDATE finance.payments SET refunded_amount=200000','23514');
UPDATE finance.payments SET refunded_amount=200000,status='PARTIALLY_REFUNDED' WHERE id=:A;
INSERT INTO finance.refunds(organization_id,id,student_id,payment_id,amount,method,reason,approved_by) VALUES (:A,:A,:A,:A,50000,'CASH','nham','00000000-0000-0000-0000-0000000000a1');
SELECT t.must_fail(format('INSERT INTO finance.refunds(organization_id,student_id,payment_id,amount,method,reason,reverses_id,approved_by) VALUES (%L,%L,%L,%s,''CASH'',''dao'',%L,''00000000-0000-0000-0000-0000000000a1'')',:A,:A,x.payment,x.amount,:A),x.want)
 FROM (VALUES (:A,-40000,'23503'),(:B,-50000,'23503'),(:A,50000,'23514')) x(payment,amount,want);
INSERT INTO finance.refunds(organization_id,student_id,payment_id,amount,method,reason,reverses_id,approved_by) VALUES (:A,:A,:A,-50000,'CASH','dao',:A,'00000000-0000-0000-0000-0000000000a1');
SELECT t.eq('doi chieu hoan tien sach', (SELECT count(*) FROM finance.payment_mismatches), 0::bigint);
-- ghi danh phai dung hoc sinh
INSERT INTO learning.students(organization_id,id,home_branch_id,code,full_name) VALUES (:A,'aaaaaaaa-0000-0000-0000-000000000004',:A,'HS2','Em 2');
SELECT t.must_fail('INSERT INTO learning.attendance_records(organization_id,session_id,student_id,enrollment_id) SELECT organization_id,id,''aaaaaaaa-0000-0000-0000-000000000004'',organization_id FROM learning.class_sessions LIMIT 1','23503');
SELECT t.must_fail('INSERT INTO finance.receivables(organization_id,branch_id,student_id,enrollment_id,kind,source_key,original_amount,calculation) VALUES ('||quote_literal(:A)||','||quote_literal(:A)||',''aaaaaaaa-0000-0000-0000-000000000004'','||quote_literal(:A)||',''MONTHLY'',''sai hoc sinh'',1,''{}'')','23503');
-- hoc bu: vang buoi bu thi xep duoc luot khac, con hieu luc thi khong
INSERT INTO learning.class_sessions(organization_id,id,branch_id,class_id,planned_date,starts_at,ends_at)
 SELECT :A,('aaaaaaaa-0000-0000-0000-0000000001'||d)::uuid,:A,:A,'2027-02-01'::date+d,'2027-02-01'::timestamptz+d*interval '1 day','2027-02-01'::timestamptz+d*interval '1 day'+interval '90 min' FROM generate_series(10,12) d;
CREATE FUNCTION pg_temp.makeup(s int) RETURNS text LANGUAGE sql AS $$
 SELECT format('INSERT INTO learning.attendance_records(organization_id,session_id,student_id,enrollment_id,makeup_for_session_id) SELECT organization_id,%L,student_id,enrollment_id,session_id FROM learning.attendance_records WHERE status=''ABSENT'' AND makeup_for_session_id IS NULL', 'aaaaaaaa-0000-0000-0000-0000000001'||s) $$;
SELECT pg_temp.makeup(10) \gexec
SELECT t.must_fail(pg_temp.makeup(11),'23505');
UPDATE learning.attendance_records SET status='EXCUSED' WHERE makeup_for_session_id IS NOT NULL;
SELECT pg_temp.makeup(11) \gexec
SELECT t.must_fail(pg_temp.makeup(12),'23505');
SELECT t.must_fail('UPDATE learning.attendance_records SET status=''PRESENT'' WHERE session_id=''aaaaaaaa-0000-0000-0000-000000000110''','23505');
-- buoi da huy la lich su, buoi da diem danh thi khoa ngoai chan
UPDATE learning.class_sessions SET status='CANCELLED', cancel_reason='x' WHERE id='aaaaaaaa-0000-0000-0000-000000000112';
DELETE FROM learning.class_sessions WHERE id='aaaaaaaa-0000-0000-0000-000000000112';
SELECT t.eq('khong xoa duoc buoi da huy', (SELECT count(*) FROM learning.class_sessions WHERE status='CANCELLED'), 1::bigint);
SELECT t.must_fail('DELETE FROM learning.class_sessions WHERE id=''aaaaaaaa-0000-0000-0000-000000000110''','23503');
SELECT t.must_fail('UPDATE finance.session_ledger_entries SET delta=5','42501');
SELECT t.must_fail('DELETE FROM platform.audit_logs','42501');
SELECT t.must_fail('DELETE FROM finance.payments','42501');
-- xoa ho so: chi mo voi hoc sinh da danh dau erased_at, con lai van chi them dong
INSERT INTO learning.consent_forms(organization_id,id,version,purpose,body) VALUES (:A,:A,1,'X','X');
INSERT INTO learning.consent_records(organization_id,student_id,guardian_id,form_id,decision,method,evidence_note,decided_at,guardian_name,relation) VALUES (:A,:A,:A,:A,'GRANTED','PAPER','X',now(),'PH','MOTHER');
INSERT INTO learning.attendance_changes(organization_id,attendance_id,version,new_status,reason) SELECT organization_id,id,99,'PRESENT','ly do' FROM learning.attendance_records WHERE student_id=:A LIMIT 1;
UPDATE learning.consent_records SET guardian_name='sua'; DELETE FROM learning.consent_records; UPDATE learning.attendance_changes SET reason=NULL;
DELETE FROM learning.students WHERE id='aaaaaaaa-0000-0000-0000-000000000004';
SELECT t.eq('dong y va ly do khong bi sua', (SELECT c.guardian_name||' '||h.reason FROM learning.consent_records c, learning.attendance_changes h), 'PH ly do');
SELECT t.eq('hoc sinh chua danh dau thi khong xoa duoc', (SELECT count(*) FROM learning.students), 2::bigint);
SELECT t.must_fail('UPDATE learning.consent_records SET decision=''DECLINED''','42501');
SELECT t.must_fail('UPDATE learning.students SET erased_at=now()','23514');
UPDATE learning.students SET erased_at=now(), archived_at=now();
SELECT t.must_fail('DELETE FROM learning.students WHERE id='||quote_literal(:A),'23503');
UPDATE learning.consent_records SET guardian_id=NULL, guardian_name='x'; UPDATE learning.attendance_changes SET reason=NULL;
SELECT t.eq('da danh dau thi bo duoc ten', (SELECT c.guardian_name||coalesce(h.reason,'') FROM learning.consent_records c, learning.attendance_changes h), 'x');
SELECT count(*) AS so_bang FROM information_schema.tables WHERE table_type='BASE TABLE' AND table_schema IN ('identity','learning','finance','bankfeed','platform');
RESET ROLE;
SELECT 'thieu RLS: '||string_agg(relnamespace::regnamespace||'.'||relname,', ') FROM pg_class WHERE relkind='r' AND NOT relrowsecurity AND relnamespace::regnamespace::text IN ('identity','learning','finance','bankfeed','platform');
