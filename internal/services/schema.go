package services

var Schemas = map[string]string{
	"identity": `CREATE TABLE IF NOT EXISTS universities(id INTEGER PRIMARY KEY,name TEXT NOT NULL,code TEXT NOT NULL UNIQUE);
CREATE TABLE IF NOT EXISTS users(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL REFERENCES universities(id),name TEXT NOT NULL,email TEXT NOT NULL UNIQUE,password TEXT NOT NULL,role TEXT NOT NULL CHECK(role IN ('owner','dean','teacher','student')),group_id INTEGER,teacher_id INTEGER);
CREATE INDEX IF NOT EXISTS users_tenant ON users(university_id,group_id);`,
	"directory": `CREATE TABLE IF NOT EXISTS groups(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,name TEXT NOT NULL,course INTEGER NOT NULL CHECK(course BETWEEN 1 AND 6),UNIQUE(university_id,name));
CREATE TABLE IF NOT EXISTS teachers(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,name TEXT NOT NULL,department TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS subjects(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,name TEXT NOT NULL,description TEXT NOT NULL DEFAULT '',UNIQUE(university_id,name));`,
	"schedule": `CREATE TABLE IF NOT EXISTS lessons(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,group_id INTEGER NOT NULL,subject_id INTEGER NOT NULL,teacher_id INTEGER NOT NULL,day TEXT NOT NULL,slot INTEGER NOT NULL CHECK(slot BETWEEN 0 AND 4),room TEXT NOT NULL,kind TEXT NOT NULL CHECK(kind IN ('Лекція','Практика','Лабораторна')),UNIQUE(university_id,group_id,day,slot),UNIQUE(university_id,teacher_id,day,slot));
CREATE INDEX IF NOT EXISTS lessons_week ON lessons(university_id,day);`,
	"grades": `CREATE TABLE IF NOT EXISTS grades(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,student_id INTEGER NOT NULL,subject_id INTEGER NOT NULL,value INTEGER NOT NULL,day TEXT NOT NULL,work TEXT NOT NULL,author_id INTEGER NOT NULL DEFAULT 0,scale INTEGER NOT NULL DEFAULT 5 CHECK(scale IN (5,100)),CHECK((scale=5 AND value BETWEEN 2 AND 5) OR (scale=100 AND value BETWEEN 0 AND 100)));
CREATE INDEX IF NOT EXISTS grades_student ON grades(university_id,student_id,day);`,
	"campus": `CREATE TABLE IF NOT EXISTS assignments(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,teacher_id INTEGER NOT NULL,group_id INTEGER NOT NULL,subject_id INTEGER NOT NULL,title TEXT NOT NULL,body TEXT NOT NULL,due TEXT NOT NULL,created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS submissions(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,assignment_id INTEGER NOT NULL REFERENCES assignments(id) ON DELETE CASCADE,student_id INTEGER NOT NULL,body TEXT NOT NULL,link TEXT NOT NULL DEFAULT '',feedback TEXT NOT NULL DEFAULT '',status TEXT NOT NULL DEFAULT 'submitted',updated_at TEXT NOT NULL,UNIQUE(assignment_id,student_id));
CREATE TABLE IF NOT EXISTS messages(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,sender_id INTEGER NOT NULL,recipient_id INTEGER NOT NULL,body TEXT NOT NULL,created_at TEXT NOT NULL,read_at TEXT);
CREATE INDEX IF NOT EXISTS message_thread ON messages(university_id,sender_id,recipient_id,id);
CREATE TABLE IF NOT EXISTS announcements(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,author_id INTEGER NOT NULL,title TEXT NOT NULL,body TEXT NOT NULL,created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS announcement_reads(announcement_id INTEGER NOT NULL REFERENCES announcements(id) ON DELETE CASCADE,user_id INTEGER NOT NULL,PRIMARY KEY(announcement_id,user_id));
CREATE TABLE IF NOT EXISTS attendance(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,group_id INTEGER NOT NULL,student_id INTEGER NOT NULL,day TEXT NOT NULL,status TEXT NOT NULL CHECK(status IN ('present','absent','excused')),marked_by INTEGER NOT NULL,UNIQUE(university_id,student_id,day));
CREATE TABLE IF NOT EXISTS campus_settings(university_id INTEGER PRIMARY KEY,alert_active INTEGER NOT NULL DEFAULT 0);`,
	"assistant": `CREATE TABLE IF NOT EXISTS ai_chats(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,user_id INTEGER NOT NULL,session_scope TEXT NOT NULL DEFAULT '',role TEXT NOT NULL,task TEXT NOT NULL,question TEXT NOT NULL,answer TEXT NOT NULL,structured TEXT NOT NULL DEFAULT '{}',input_tokens INTEGER NOT NULL DEFAULT 0,output_tokens INTEGER NOT NULL DEFAULT 0,created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS ai_notes(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,user_id INTEGER NOT NULL,session_scope TEXT NOT NULL DEFAULT '',title TEXT NOT NULL,body TEXT NOT NULL,created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS ai_faq(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,question TEXT NOT NULL,answer TEXT NOT NULL,enabled INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS ai_routes(university_id INTEGER NOT NULL,category TEXT NOT NULL,department TEXT NOT NULL,PRIMARY KEY(university_id,category));
CREATE TABLE IF NOT EXISTS document_requests(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,user_id INTEGER NOT NULL,session_scope TEXT NOT NULL DEFAULT '',category TEXT NOT NULL,purpose TEXT NOT NULL,department TEXT NOT NULL,status TEXT NOT NULL DEFAULT 'submitted',reply TEXT NOT NULL DEFAULT '',reviewed_by INTEGER,created_at TEXT NOT NULL,updated_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS user_plans(university_id INTEGER NOT NULL,user_id INTEGER NOT NULL,plan TEXT NOT NULL CHECK(plan IN ('base','pro')),status TEXT NOT NULL DEFAULT 'active',updated_at TEXT NOT NULL,PRIMARY KEY(university_id,user_id));
CREATE TABLE IF NOT EXISTS plan_requests(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,user_id INTEGER NOT NULL,plan TEXT NOT NULL,created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS ai_calls(id INTEGER PRIMARY KEY,university_id INTEGER NOT NULL,user_id INTEGER NOT NULL,session_scope TEXT NOT NULL DEFAULT '',status TEXT NOT NULL,created_at TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS ai_chat_owner ON ai_chats(university_id,user_id,session_scope,id);
CREATE INDEX IF NOT EXISTS ai_calls_limit ON ai_calls(user_id,created_at);`,
}
