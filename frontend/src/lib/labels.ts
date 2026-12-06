// Подписи enum схемы. Единственное место, где enum превращается в русский текст.
import type {
  ClassroomRequirement,
  GroupType,
  ImportCellErrorCode,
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

export const roleLabel: Record<UserRole, string> = {
  admin: 'Администратор',
  dispatcher: 'Диспетчер',
  assistant: 'Ассистент',
  seniorLecturer: 'Ст. преподаватель',
  associateProfessor: 'Доцент',
  professor: 'Профессор',
  departmentHead: 'Зав. кафедрой',
  dean: 'Декан',
  system: 'Система',
};

/** Роли-должности: такие пользователи — преподаватели (описание UserRole) */
export const teacherRoles: UserRole[] = [
  'assistant',
  'seniorLecturer',
  'associateProfessor',
  'professor',
  'departmentHead',
  'dean',
];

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
  record: 'Запись',
  fileImport: 'Файл импорта',
};

export const studyFormLabel: Record<StudyForm, string> = {
  fullTime: 'Очная',
  partTime: 'Заочная',
  postgraduate: 'Аспирантура',
};

/** Метка формы обучения в таблицах: у очников метки нет */
export const studyFormTag: Record<StudyForm, string | null> = {
  fullTime: null,
  partTime: 'З',
  postgraduate: 'А',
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
  deletedRecordWithDistribution: 'удалена с часами',
};

export const recordIssueText: Record<RecordIssue, string> = {
  overDistributed: 'Распределено больше часов, чем в записи.',
  deletedDiscipline: 'Дисциплина записи удалена из справочника.',
  deletedGroup: 'Группа записи удалена из справочника.',
  deletedClassroom: 'Аудитория записи удалена из справочника.',
  deletedTeacher:
    'Часть часов назначена удалённому преподавателю. Они считаются в нагрузке, пока назначение не снимут.',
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

/** Ошибки ячеек шахматки (ImportCellError.code). Значение ячейки показывается рядом, в подписи его нет */
export const importCellErrorLabel: Record<ImportCellErrorCode, string> = {
  missingColumn: 'Нет обязательной колонки',
  unknownDepartment: 'Кафедры нет на листе «КафедраMap» или она отличается от других листов',
  unexpectedJob: 'Не распознана должность преподавателя',
  unknownTeacher: 'Преподавателя колонки нет на листе «КафедраMap»',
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
  teacherNotFound: 'Пользователь в системе не преподаватель',
};
