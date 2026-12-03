-- The starting demo data. All of it is fake. Passwords are set by db.Reset.

INSERT INTO student (student_id, full_name, email, admission_year) VALUES
    ('25B000101', 'Test Student One', 'student.one@example.com', 2025),
    ('25B000102', 'Test Student Two', 'student.two@example.com', 2025),
    ('24B000105', 'Test Student Three', 'student.three@example.com', 2024),
    ('25B000103', 'Test Student Four', 'student.four@example.com', 2025);

INSERT INTO instructor (instructor_id, full_name, email, department) VALUES
    (1, 'Test Instructor A', 'instr.a@example.com', 'Computer Science'),
    (2, 'Test Instructor B', 'instr.b@example.com', 'Mathematics'),
    (3, 'Test Instructor C', 'instr.c@example.com', 'Physics'),
    (4, 'Test Instructor D', 'instr.d@example.com', 'Computer Science');

INSERT INTO course (course_code, title, credits, seats_total, day_of_week, start_time, end_time, room, instructor_id) VALUES
    ('CS101', 'Intro to Programming', 3, 2, 'Mon', '10:00', '11:30', '301', 1),
    ('CS150', 'Web Basics', 3, 20, 'Mon', '10:30', '12:00', '214', 3),
    ('MA201', 'Calculus II', 4, 30, 'Tue', '09:00', '10:30', '412', 2),
    ('CS201', 'Data Structures', 3, 25, 'Wed', '10:00', '11:30', '301', 1),
    ('PH110', 'Physics I', 4, 25, 'Thu', '13:00', '14:30', '105', 3),
    ('EN101', 'Academic English', 2, 30, 'Fri', '09:00', '10:30', '220', 2),
    ('CS110', 'Computer Literacy', 2, 30, 'Fri', '13:00', '14:30', '301', 1),
    ('CS210', 'Intro to Databases', 3, 20, 'Thu', '10:00', '11:30', '214', 1);

INSERT INTO enrollment (enrollment_id, student_id, course_code, enroll_date, status) VALUES
    (1, '25B000101', 'CS101', '2026-08-25', 'Confirmed'),
    (2, '25B000102', 'CS101', '2026-08-25', 'Confirmed'),
    (3, '24B000105', 'MA201', '2026-08-26', 'Confirmed'),
    (4, '25B000101', 'CS110', '2026-01-20', 'Completed'),
    (5, '25B000101', 'EN101', '2026-08-27', 'Confirmed'),
    (6, '25B000102', 'PH110', '2026-08-27', 'Confirmed'),
    (7, '25B000103', 'MA201', '2026-08-28', 'Confirmed'),
    (8, '25B000103', 'PH110', '2026-08-28', 'Confirmed'),
    -- Past terms, so that the transcript has something to show.
    (9, '24B000105', 'CS110', '2025-01-20', 'Completed'),
    (10, '24B000105', 'EN101', '2025-08-25', 'Completed'),
    (11, '24B000105', 'PH110', '2025-08-25', 'Completed'),
    (12, '25B000103', 'CS110', '2026-01-20', 'Completed');

INSERT INTO prerequisite (course_code, required_course_code) VALUES
    ('CS201', 'CS101'),
    ('CS210', 'CS110');

INSERT INTO complaint (complaint_id, student_id, course_code, subject, message, status, reply, answered_by, answered_at, created_at) VALUES
    (1, '25B000101', 'CS101', 'Classroom is too small',
     'There are not enough chairs in the CS101 classroom. Can it be moved?',
     'Open', '', '', NULL, '2026-09-15 09:30:00+05'),
    (2, '25B000102', NULL, 'Wrong email in my profile',
     'The email address in my student profile is spelled wrong.',
     'Resolved', 'Thank you, we have corrected your email address.', 'Registrar Staff',
     '2026-09-11 10:00:00+05', '2026-09-10 14:05:00+05');

INSERT INTO attendance (enrollment_id, class_date, present) VALUES
    (1, '2026-09-07', TRUE),
    (2, '2026-09-07', TRUE),
    (1, '2026-09-14', TRUE),
    (2, '2026-09-14', FALSE),
    (3, '2026-09-08', TRUE),
    (7, '2026-09-08', FALSE),
    -- Student Four has missed MA201 three times: 4.5 of the 6 hours allowed.
    (3, '2026-09-15', TRUE),
    (7, '2026-09-15', FALSE),
    (7, '2026-09-22', FALSE),
    (7, '2026-09-29', TRUE);

-- Two attestations of 30 and a final of 40 (grading.go). A finished course keeps
-- its published letter. Student Four's CS110 has 52 points but is an F: the final
-- was 9.4 or less, so the course can be retaken.
INSERT INTO grade (enrollment_id, attestation1, attestation2, final_exam, letter) VALUES
    (1, 27, 26, 32, NULL),      -- CS101 in progress, all parts in: 85, B+ when published
    (3, 22, 21, NULL, NULL),    -- MA201 in progress, the final is still to come
    (4, 28, 27, 36, 'A-'),      -- 91
    (9, 24, 23, 31, 'B-'),      -- 78
    (10, 27, 26, 35, 'B+'),     -- 88
    (11, 20, 19, 25, 'C-'),     -- 64
    (12, 22, 22, 8, 'F');       -- 52, but the final is 9.4 or less

INSERT INTO user_account (login, role, student_id, instructor_id) VALUES
    ('25B000101', 'student', '25B000101', NULL),
    ('25B000102', 'student', '25B000102', NULL),
    ('24B000105', 'student', '24B000105', NULL),
    ('25B000103', 'student', '25B000103', NULL),
    ('instr.a@example.com', 'instructor', NULL, 1),
    ('instr.b@example.com', 'instructor', NULL, 2),
    ('instr.c@example.com', 'instructor', NULL, 3),
    ('instr.d@example.com', 'instructor', NULL, 4),
    ('registrar@example.com', 'registrar', NULL, NULL);

INSERT INTO news (news_id, title, body, category, pinned, author, created_at) VALUES
    (1, 'Registration for the spring term',
     'Registration for spring courses opens on November 9 and closes on November 20. Check your prerequisites before you enroll.',
     'Registration', TRUE, 'Registrar Staff', '2026-10-23 17:50:00+05'),
    (2, 'CS201 class is cancelled on Wednesday',
     'The CS201 class on Wednesday, November 4 is cancelled. A make-up class will be announced separately.',
     'Cancellation', FALSE, 'Registrar Staff', '2026-10-30 11:16:00+05'),
    (3, 'Midterm results are published',
     'Midterm results for all courses are now visible on the My grades page. Questions about scores go to your instructor.',
     'Exams', FALSE, 'Registrar Staff', '2026-10-26 10:00:00+05'),
    (4, 'Republic Day holiday',
     'October 25 is Republic Day. Because it falls on a Sunday, Monday, October 26 is a day off.',
     'Holiday', FALSE, 'Registrar Staff', '2026-10-16 12:00:00+05');

-- News for one course, and news for instructors only.
INSERT INTO news (news_id, title, body, category, pinned, author, audience, course_code, created_at) VALUES
    (5, 'CS101 moves to room 214 on Monday',
     'On Monday, November 9 the CS101 class takes place in room 214, because room 301 is being repaired.',
     'General', FALSE, 'Registrar Staff', 'All', 'CS101', '2026-11-05 09:00:00+05'),
    (6, 'Final grades are due by December 18',
     'Please enter and publish the final grades of your courses by December 18.',
     'Exams', FALSE, 'Registrar Staff', 'Instructors', NULL, '2026-11-02 15:30:00+05');

-- The med center. The names are made up. Every specialist has other days, hours
-- and a different length of a visit.
INSERT INTO med_specialist (specialist_id, full_name, specialty, room, work_days, start_time, end_time, slot_minutes) VALUES
    (1, 'Test Doctor A', 'General practitioner', '101', '{Mon,Tue,Wed,Thu,Fri}', '09:00', '17:00', 20),
    (2, 'Test Doctor B', 'Dentist', '104', '{Mon,Wed,Fri}', '10:00', '16:00', 30),
    (3, 'Test Psychologist C', 'Psychologist', '107', '{Tue,Thu}', '12:00', '18:00', 45),
    (4, 'Test Nurse D', 'Nurse', '102', '{Mon,Tue,Wed,Thu,Fri,Sat}', '08:30', '13:00', 15);

-- Appointments are counted from the day of the reset, so the demo always has some
-- coming up. Almaty is UTC+5: today there is the date of now() + 5 hours, and a
-- time there minus 5 hours is the same moment in UTC.
-- Test Student One sees the general practitioner on the next working day at 10:00
-- (Fri, Sat, Sun go to Monday), and the psychologist on the next Tue or Thu at 15:00.
-- Test Student Two saw the nurse today at 08:30 (on Sunday: yesterday) and the desk
-- has not marked it yet, so the registrar can show Done.
WITH today AS (SELECT (now() AT TIME ZONE 'UTC' + INTERVAL '5 hours')::date AS day,
                      EXTRACT(ISODOW FROM now() AT TIME ZONE 'UTC' + INTERVAL '5 hours')::int AS dow)
INSERT INTO med_appointment (specialist_id, student_id, starts_at, reason, status, created_at)
SELECT 1, '25B000101',
       (day + (CASE dow WHEN 5 THEN 3 WHEN 6 THEN 2 ELSE 1 END) + TIME '10:00' - INTERVAL '5 hours') AT TIME ZONE 'UTC',
       'Check-up after a cold', 'Booked', now()
FROM today
UNION ALL
SELECT 3, '25B000101',
       (day + (CASE dow WHEN 1 THEN 1 WHEN 2 THEN 2 WHEN 3 THEN 1 WHEN 4 THEN 5 WHEN 5 THEN 4 WHEN 6 THEN 3 ELSE 2 END)
            + TIME '15:00' - INTERVAL '5 hours') AT TIME ZONE 'UTC',
       'Stress before the exams', 'Booked', now()
FROM today
UNION ALL
SELECT 4, '25B000102',
       (day - (CASE dow WHEN 7 THEN 1 ELSE 0 END) + TIME '08:30' - INTERVAL '5 hours') AT TIME ZONE 'UTC',
       'Blood pressure check', 'Booked', now() - INTERVAL '2 days'
FROM today;

-- The made-up names in Russian and Kazakh (schema.sql, table translation). They
-- were written in English, so English needs no rows. Specialties and the kinds of
-- lessons are words of the page and are translated there, with t().
INSERT INTO translation (source, lang, text) VALUES
    ('Intro to Programming', 'ru', 'Введение в программирование'),
    ('Intro to Programming', 'kk', 'Бағдарламалауға кіріспе'),
    ('Web Basics', 'ru', 'Основы веба'),
    ('Web Basics', 'kk', 'Веб негіздері'),
    ('Calculus II', 'ru', 'Математический анализ II'),
    ('Calculus II', 'kk', 'Математикалық талдау II'),
    ('Data Structures', 'ru', 'Структуры данных'),
    ('Data Structures', 'kk', 'Деректер құрылымдары'),
    ('Physics I', 'ru', 'Физика I'),
    ('Physics I', 'kk', 'Физика I'),
    ('Academic English', 'ru', 'Академический английский'),
    ('Academic English', 'kk', 'Академиялық ағылшын тілі'),
    ('Computer Literacy', 'ru', 'Компьютерная грамотность'),
    ('Computer Literacy', 'kk', 'Компьютерлік сауаттылық'),
    ('Intro to Databases', 'ru', 'Введение в базы данных'),
    ('Intro to Databases', 'kk', 'Деректер қорына кіріспе'),
    ('Test Instructor A', 'ru', 'Тестовый преподаватель A'),
    ('Test Instructor A', 'kk', 'Тестілік оқытушы A'),
    ('Test Instructor B', 'ru', 'Тестовый преподаватель B'),
    ('Test Instructor B', 'kk', 'Тестілік оқытушы B'),
    ('Test Instructor C', 'ru', 'Тестовый преподаватель C'),
    ('Test Instructor C', 'kk', 'Тестілік оқытушы C'),
    ('Test Instructor D', 'ru', 'Тестовый преподаватель D'),
    ('Test Instructor D', 'kk', 'Тестілік оқытушы D'),
    ('Test Student One', 'ru', 'Тестовый студент 1'),
    ('Test Student One', 'kk', 'Тестілік студент 1'),
    ('Test Student Two', 'ru', 'Тестовый студент 2'),
    ('Test Student Two', 'kk', 'Тестілік студент 2'),
    ('Test Student Three', 'ru', 'Тестовый студент 3'),
    ('Test Student Three', 'kk', 'Тестілік студент 3'),
    ('Test Student Four', 'ru', 'Тестовый студент 4'),
    ('Test Student Four', 'kk', 'Тестілік студент 4'),
    ('Test Doctor A', 'ru', 'Тестовый врач A'),
    ('Test Doctor A', 'kk', 'Тестілік дәрігер A'),
    ('Test Doctor B', 'ru', 'Тестовый врач B'),
    ('Test Doctor B', 'kk', 'Тестілік дәрігер B'),
    ('Test Psychologist C', 'ru', 'Тестовый психолог C'),
    ('Test Psychologist C', 'kk', 'Тестілік психолог C'),
    ('Test Nurse D', 'ru', 'Тестовая медсестра D'),
    ('Test Nurse D', 'kk', 'Тестілік мейірбике D'),
    ('Computer Science', 'ru', 'Компьютерные науки'),
    ('Computer Science', 'kk', 'Компьютерлік ғылымдар'),
    ('Mathematics', 'ru', 'Математика'),
    ('Mathematics', 'kk', 'Математика'),
    ('Physics', 'ru', 'Физика'),
    ('Physics', 'kk', 'Физика'),
    ('Registration for the spring term', 'ru', 'Регистрация на весенний семестр'),
    ('Registration for the spring term', 'kk', 'Көктемгі семестрге тіркелу'),
    ('Registration for spring courses opens on November 9 and closes on November 20. Check your prerequisites before you enroll.', 'ru', 'Регистрация на весенние курсы открывается 9 ноября и закрывается 20 ноября. Перед записью проверьте пререквизиты.'),
    ('Registration for spring courses opens on November 9 and closes on November 20. Check your prerequisites before you enroll.', 'kk', 'Көктемгі курстарға тіркелу 9 қарашада ашылып, 20 қарашада жабылады. Жазылмас бұрын пререквизиттеріңізді тексеріңіз.'),
    ('CS201 class is cancelled on Wednesday', 'ru', 'Занятие CS201 в среду отменяется'),
    ('CS201 class is cancelled on Wednesday', 'kk', 'Сәрсенбідегі CS201 сабағы өтпейді'),
    ('The CS201 class on Wednesday, November 4 is cancelled. A make-up class will be announced separately.', 'ru', 'Занятие CS201 в среду, 4 ноября, отменяется. О замене сообщим отдельно.'),
    ('The CS201 class on Wednesday, November 4 is cancelled. A make-up class will be announced separately.', 'kk', '4 қараша, сәрсенбідегі CS201 сабағы өтпейді. Өтеу сабағы туралы бөлек хабарланады.'),
    ('Midterm results are published', 'ru', 'Опубликованы результаты рубежного контроля'),
    ('Midterm results are published', 'kk', 'Аралық бақылау нәтижелері жарияланды'),
    ('Midterm results for all courses are now visible on the My grades page. Questions about scores go to your instructor.', 'ru', 'Результаты рубежного контроля по всем курсам уже видны на странице «Мои оценки». С вопросами о баллах обращайтесь к преподавателю.'),
    ('Midterm results for all courses are now visible on the My grades page. Questions about scores go to your instructor.', 'kk', 'Барлық курстар бойынша аралық бақылау нәтижелері «Менің бағаларым» бетінде көрінеді. Ұпайлар туралы сұрақтарды оқытушыңызға қойыңыз.'),
    ('Republic Day holiday', 'ru', 'Выходной в День Республики'),
    ('Republic Day holiday', 'kk', 'Республика күніне орай демалыс'),
    ('October 25 is Republic Day. Because it falls on a Sunday, Monday, October 26 is a day off.', 'ru', '25 октября — День Республики. Он выпадает на воскресенье, поэтому понедельник, 26 октября, — выходной.'),
    ('October 25 is Republic Day. Because it falls on a Sunday, Monday, October 26 is a day off.', 'kk', '25 қазан — Республика күні. Ол жексенбіге сәйкес келгендіктен, 26 қазан, дүйсенбі — демалыс күні.'),
    ('CS101 moves to room 214 on Monday', 'ru', 'В понедельник CS101 проходит в аудитории 214'),
    ('CS101 moves to room 214 on Monday', 'kk', 'Дүйсенбіде CS101 сабағы 214 аудиторияда'),
    ('On Monday, November 9 the CS101 class takes place in room 214, because room 301 is being repaired.', 'ru', 'В понедельник, 9 ноября, занятие CS101 пройдёт в аудитории 214: в аудитории 301 идёт ремонт.'),
    ('On Monday, November 9 the CS101 class takes place in room 214, because room 301 is being repaired.', 'kk', '9 қараша, дүйсенбіде CS101 сабағы 214 аудиторияда өтеді, себебі 301 аудиторияда жөндеу жүріп жатыр.'),
    ('Final grades are due by December 18', 'ru', 'Итоговые оценки — до 18 декабря'),
    ('Final grades are due by December 18', 'kk', 'Қорытынды бағалар — 18 желтоқсанға дейін'),
    ('Please enter and publish the final grades of your courses by December 18.', 'ru', 'Пожалуйста, внесите и опубликуйте итоговые оценки по своим курсам до 18 декабря.'),
    ('Please enter and publish the final grades of your courses by December 18.', 'kk', 'Курстарыңыздың қорытынды бағаларын 18 желтоқсанға дейін енгізіп, жариялаңыз.');

-- Rows above were written with fixed ids, so the counters must continue after them.
SELECT setval(pg_get_serial_sequence('instructor', 'instructor_id'), (SELECT MAX(instructor_id) FROM instructor));
SELECT setval(pg_get_serial_sequence('enrollment', 'enrollment_id'), (SELECT MAX(enrollment_id) FROM enrollment));
SELECT setval(pg_get_serial_sequence('complaint', 'complaint_id'), (SELECT MAX(complaint_id) FROM complaint));
SELECT setval(pg_get_serial_sequence('news', 'news_id'), (SELECT MAX(news_id) FROM news));
SELECT setval(pg_get_serial_sequence('med_specialist', 'specialist_id'), (SELECT MAX(specialist_id) FROM med_specialist));
