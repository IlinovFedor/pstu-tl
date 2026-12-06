// Подписи enum схемы. Единственное место, где enum превращается в русский текст.
import type {
  ClassroomRequirement,
  GroupType,
  ImportCellErrorCode,
  Job,
  LogEntityType,
  LogSetKind,
  RecordIssue,
  RecordType,
  StudyForm,
  Subgroup,
  UserRole,
} from '@/api/types';

/** Вид занятий, коротко — как в шахматке (комментарии к RecordType) */
export const recordTypeShort: Record<RecordType, string> = {
  lecture: 'Лек',
  practice: 'Пр',
  ksr: 'КСР',
  lab: 'Лаб',
  exam: 'Экз',
  pass: 'Зач',
  diffPass: 'ДифЗач',
  courseWork: 'КР',
  courseProject: 'КП',
  controlWork: 'КонтрРаб',
  studyPractice: 'УчПр',
  industrialPractice: 'ПрПр',
  preGraduatePractice: 'ПредПр',
  thesis: 'РукВКР',
  gek: 'ГЭК',
  stateExam: 'ГосЭкз',
  thesisReview: 'Рец',
};

/** Вид занятий полностью — для списков выбора и подсказок */
export const recordTypeLabel: Record<RecordType, string> = {
  lecture: 'Лекции',
  practice: 'Практика',
  ksr: 'КСР',
  lab: 'Лабораторные',
  exam: 'Экзамен',
  pass: 'Зачёт',
  diffPass: 'Дифф. зачёт',
  courseWork: 'Курсовая работа',
  courseProject: 'Курсовой проект',
  controlWork: 'Контрольная работа',
  studyPractice: 'Учебная практика',
  industrialPractice: 'Производственная практика',
  preGraduatePractice: 'Преддипломная практика',
  thesis: 'Руководство ВКР',
  gek: 'ГЭК',
  stateExam: 'Госэкзамен',
  thesisReview: 'Рецензирование',
};

/** Порядок видов занятий — как в enum схемы */
export const recordTypes = Object.keys(recordTypeShort) as RecordType[];

/** Вид учётки (UserRole) */
export const roleLabel: Record<UserRole, string> = {
  system: 'Система',
  admin: 'Администратор',
  user: 'Пользователь',
};

/** Должность в составе года (Job) */
export const jobLabel: Record<Job, string> = {
  dispatcher: 'Диспетчер',
  assistant: 'Ассистент',
  seniorLecturer: 'Ст. преподаватель',
  associateProfessor: 'Доцент',
  professor: 'Профессор',
  departmentHead: 'Зав. кафедрой',
  dean: 'Декан',
};

/** Должность коротко — рядом с ФИО в ведомости */
export const jobShort: Record<Job, string> = {
  dispatcher: 'дисп.',
  assistant: 'асс.',
  seniorLecturer: 'ст. преп.',
  associateProfessor: 'доц.',
  professor: 'проф.',
  departmentHead: 'зав. каф.',
  dean: 'декан',
};

/** Порядок должностей в списках выбора: диспетчер, затем преподавательские по старшинству */
export const jobs = Object.keys(jobLabel) as Job[];

/** Преподавательская должность: есть ставка, назначаются часы (описание Job) */
export const isTeacherJob = (job: Job) => job !== 'dispatcher';

export const logSetKindLabel: Record<LogSetKind, string> = {
  create: 'Создание',
  update: 'Правка',
  delete: 'Удаление',
  restore: 'Восстановление',
  batchEdit: 'Массовая правка',
  import: 'Импорт',
  fileDelete: 'Удаление файла',
  fileRestore: 'Восстановление файла',
  revert: 'Откат',
  autofill: 'Автозаполнение',
  autoremove: 'Автоудаление',
  passwordChange: 'Смена паролей',
};

export const entityTypeLabel: Record<LogEntityType, string> = {
  faculty: 'Факультет',
  department: 'Кафедра',
  building: 'Корпус',
  classroom: 'Аудитория',
  specialization: 'Специальность',
  discipline: 'Дисциплина',
  group: 'Группа',
  user: 'Пользователь',
  year: 'Год',
  yearTeacher: 'Состав года',
  record: 'Запись',
  fileImport: 'Файл импорта',
};

export const requirementShort: Record<ClassroomRequirement, string> = {
  interactiveBoard: 'ИД',
  multimedia: 'МА',
  markerBoard: 'МД',
};

export const requirementLabel: Record<ClassroomRequirement, string> = {
  interactiveBoard: 'Интерактивная доска',
  multimedia: 'Мультимедийная аудитория',
  markerBoard: 'Маркерная доска',
};

export const requirements = Object.keys(requirementShort) as ClassroomRequirement[];

/** Мягкие ошибки записи — коротко для таблицы и полностью из описания RecordIssue */
export const recordIssueShort: Record<RecordIssue, string> = {
  overDistributed: 'перераспределено',
  deletedDiscipline: 'удалённая дисциплина',
  deletedGroup: 'удалённая группа',
  deletedClassroom: 'удалённая аудитория',
  deletedTeacher: 'удалённый преподаватель',
  deletedYearTeacher: 'удалён из состава',
  deletedRecordWithDistribution: 'удалена с часами',
};

export const recordIssueText: Record<RecordIssue, string> = {
  overDistributed: 'Распределено больше часов, чем в записи.',
  deletedDiscipline: 'Дисциплина записи удалена из справочника.',
  deletedGroup: 'Группа записи удалена из справочника.',
  deletedClassroom: 'Аудитория записи удалена из справочника.',
  deletedTeacher:
    'Часть часов назначена удалённому пользователю. Они считаются в нагрузке, пока назначение не снимут.',
  deletedYearTeacher:
    'Часть часов назначена человеку, удалённому из состава года. Они считаются в нагрузке, пока назначение не снимут или человека не восстановят в составе.',
  deletedRecordWithDistribution:
    'Запись удалена, а назначения преподавателей у неё есть. Эти часы не считаются в нагрузке, пока запись не восстановят или назначения не снимут.',
};

export const subgroupLabel: Record<Subgroup, string> = {
  0: 'обе подгруппы',
  1: 'подгр. 1',
  2: 'подгр. 2',
};

export const termLabel: Record<1 | 2, string> = { 1: '1 семестр', 2: '2 семестр' };

/** Тип группы, коротко — суффикс в имени группы (комментарии к StudentGroupType) */
export const groupTypeShort: Record<GroupType, string> = {
  bachelor: 'б',
  bachelorPartTime: 'бз',
  bachelorPartTimeAccelerated: 'бзу',
  bachelorEvening: 'боз',
  bachelorEveningAccelerated: 'бозу',
  specialist: 'с',
  master: 'м',
  masterPartTime: 'мз',
  masterEvening: 'моз',
  postgraduate: 'асп',
};

export const groupTypes = Object.keys(groupTypeShort) as GroupType[];

/** Форма обучения по типу группы (описание StudyForm) */
const groupTypeForm: Record<GroupType, StudyForm> = {
  bachelor: 'fullTime',
  bachelorPartTime: 'partTime',
  bachelorPartTimeAccelerated: 'partTime',
  bachelorEvening: 'partTime',
  bachelorEveningAccelerated: 'partTime',
  specialist: 'fullTime',
  master: 'fullTime',
  masterPartTime: 'partTime',
  masterEvening: 'partTime',
  postgraduate: 'postgraduate',
};

export function studyFormOf(groupType: GroupType): StudyForm {
  return groupTypeForm[groupType];
}

export const studyFormLabel: Record<StudyForm, string> = {
  fullTime: 'Очная форма',
  partTime: 'Заочная форма',
  postgraduate: 'Аспирантура',
};

/** Ошибки ячеек шахматки (ImportCellError.code). Значение ячейки показывается рядом, в подписи его нет */
export const importCellErrorLabel: Record<ImportCellErrorCode, string> = {
  missingColumn: 'Нет обязательной колонки',
  unexpectedJob: 'Не распознана должность в заголовке колонки преподавателя',
  conflictingJob: 'У преподавателя разные должности в заголовках колонок',
  unknownTeacher: 'Часы в колонке преподавателя без имени в заголовке',
  emptyDiscipline: 'Не указана дисциплина',
  unparsableGroupCell: 'Не удалось разобрать группу',
  unexpectedGroupType: 'Неизвестный тип группы',
  unexpectedSubgroup: 'Подгруппа может быть только пустой, 1 или 2',
  unexpectedRecordType: 'Неизвестный вид занятий',
  unparsableNumber: 'Нужно целое неотрицательное число',
  unexpectedRequirement: 'Неизвестное требование к аудитории',
  unknownBuilding: 'Корпуса нет на листе «КорпусMap»',
  unknownClassroom: 'Аудитории нет в этом корпусе на листе «КорпусMap»',
  incompleteClassroom: 'Корпус и аудитория указываются вместе',
  duplicateTeacherColumn: 'Преподаватель уже есть в другой колонке',
};
