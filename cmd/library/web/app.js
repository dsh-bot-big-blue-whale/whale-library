// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

// BEGIN I18N
const SUPPORTED_LANGUAGES = Object.freeze(["zh-CN", "en-US", "ar-SA", "fr-FR", "ru-RU", "es-ES"]);
const LANGUAGES = {
  "zh-CN": {
    appTitle: "馆藏书架", appSubtitle: "本机图书馆", brandMark: "书", languageLabel: "语言",
    setupTitle: "选择馆藏根目录", setupDescription: "选择包含“管理”和“藏书”的目录。程序只读取馆藏，把用户设置保存在系统配置目录，把检索索引保存在系统缓存目录。",
    chooseLibrary: "选择目录并建立索引", choosingLibrary: "正在建立索引…", setupFirstRun: "首次运行需要先选择馆藏目录。", setupCancelled: "已取消选择。", setupFailed: "建立索引失败，请检查目录和配置。", setupConfigFailed: "无法读取用户配置，请重新选择馆藏目录。",
    searchLabel: "检索馆藏", searchPlaceholder: "输入书名、作者、分类号或文件路径", searchSubmit: "检索",
    taxonomy: "分类", taxonomySubtitle: "按当前在架目录统计", categoryListLabel: "馆藏分类", allBooks: "全部馆藏", categoryHint1: "点击分类筛选书目", categoryHint2: "检索时只查当前分类",
    localCollection: "本机馆藏", loadingIndex: "正在读取索引…", quickSearchAria: "快速检索", quickSearchLabel: "快速检索", quickRedChamber: "红楼梦", quickMath: "数学", quickElectrochemistry: "电化学",
    previousPage: "上一页", nextPage: "下一页", pageStatus: "第 {page} / {pages} 页",
    indexedLabel: "在架图书", matchedLabel: "当前匹配", shownLabel: "本页显示", indexLoading: "索引读取中", indexReady: "索引已就绪", indexUpdated: "索引更新 {time}",
    changeLibrary: "更换馆藏", aboutLicense: "关于与许可", exitApp: "退出软件", closeDialog: "关闭",
    licenseSummary: "许可证：MIT + No Capture License（MITNC-1.1，LicenseRef-MITNC-1.1）。NC 表示 No Capture，不是 NonCommercial；非排除方可以商业使用。这是源码可用许可证，不是 OSI 或 FSF 认可的开源许可证。",
    licenseWarranty: "本软件按“原样”提供，在法律允许的范围内不作任何担保。完整的保证免责声明与责任限制见许可证第 3 节。",
    licenseDistribution: "复制或分发时须保留版权、完整 LICENSE、SPDX-License-Identifier: LicenseRef-MITNC-1.1 及相关权利管理信息；Covered Artifacts 继续适用 MITNC-1.1。第三方组件保留各自许可。",
    legalSummary: "阅读完整许可证与 NOTICE（官方英文）", legalLoading: "正在读取…", legalError: "许可证文件读取失败。完整 LICENSE 和 NOTICE 也随二进制包及源码包提供。",
    bookMark: "藏", unknownAuthor: "未著录作者", bookCategory: "分类", formatSize: "格式 / 大小", callNumber: "分类号", uncategorized: "未分类", unknownSize: "未知",
    download: "下载", saving: "保存中…", saved: "已保存：{path}", saveCancelled: "已取消保存。", saveFailed: "保存失败，请稍后重试。",
    emptyResults: "没有找到匹配的馆藏。可清空检索词、切换分类，或换用作者与分类号。", searching: "正在检索…", searchFailed: "检索失败，请稍后重试。", matchStatus: "匹配 {total} 项 · 第 {page} 页", categoriesUnavailable: "分类目录暂未加载，仍可检索全部馆藏", taxonomyUpdateFailed: "分类文件更新失败，继续使用上一份有效标签。"
  },
  "en-US": {
    appTitle: "Library Shelf", appSubtitle: "Local library", brandMark: "B", languageLabel: "Language",
    setupTitle: "Choose the library root folder", setupDescription: "Choose a folder containing “管理” and “藏书”. The application only reads the collection. User settings are stored in the system configuration folder, and the search index in the system cache folder.",
    chooseLibrary: "Choose folder and build index", choosingLibrary: "Building index…", setupFirstRun: "Choose a library folder before the first use.", setupCancelled: "Selection cancelled.", setupFailed: "Could not build the index. Check the folder and configuration.", setupConfigFailed: "Could not read the user configuration. Choose the library folder again.",
    searchLabel: "Search the collection", searchPlaceholder: "Enter a title, author, call number, or file path", searchSubmit: "Search",
    taxonomy: "Categories", taxonomySubtitle: "Counts from the current collection", categoryListLabel: "Collection categories", allBooks: "All books", categoryHint1: "Select a category to filter books", categoryHint2: "Searches stay within the selected category",
    localCollection: "LOCAL COLLECTION", loadingIndex: "Reading the index…", quickSearchAria: "Quick searches", quickSearchLabel: "Quick search", quickRedChamber: "Dream of the Red Chamber", quickMath: "Mathematics", quickElectrochemistry: "Electrochemistry",
    previousPage: "Previous", nextPage: "Next", pageStatus: "Page {page} / {pages}",
    indexedLabel: "Books on shelf", matchedLabel: "Matches", shownLabel: "On this page", indexLoading: "Reading index", indexReady: "Index ready", indexUpdated: "Index updated {time}",
    changeLibrary: "Change library", aboutLicense: "About & licenses", exitApp: "Quit", closeDialog: "Close",
    licenseSummary: "License: MIT + No Capture License (MITNC-1.1, LicenseRef-MITNC-1.1). NC means No Capture, not NonCommercial; parties outside the exclusion list may use it commercially. This is a source-available license, not an open-source license approved by OSI or the FSF.",
    licenseWarranty: "This software is provided “as is”, without warranty to the extent permitted by law. Section 3 contains the full warranty disclaimer and limitation of liability.",
    licenseDistribution: "When copying or distributing, retain the copyright, complete LICENSE, SPDX-License-Identifier: LicenseRef-MITNC-1.1, and related rights-management information. Covered Artifacts remain under MITNC-1.1. Third-party components retain their own licenses.",
    legalSummary: "Read the full license and NOTICE (official English text)", legalLoading: "Loading…", legalError: "Could not read the license files. The full LICENSE and NOTICE are also included with the binary and source packages.",
    bookMark: "B", unknownAuthor: "Author not recorded", bookCategory: "Category", formatSize: "Format / size", callNumber: "Call number", uncategorized: "Uncategorized", unknownSize: "Unknown",
    download: "Download", saving: "Saving…", saved: "Saved: {path}", saveCancelled: "Save cancelled.", saveFailed: "Could not save the file. Try again later.",
    emptyResults: "No matching books. Clear the search, choose another category, or try an author or call number.", searching: "Searching…", searchFailed: "Search failed. Try again later.", matchStatus: "{total} matches · Page {page}", categoriesUnavailable: "Categories could not be loaded. You can still search all books.", taxonomyUpdateFailed: "The category file could not be updated. The last valid labels are still in use."
  },
  "ar-SA": {
    appTitle: "رف المكتبة", appSubtitle: "مكتبة محلية", brandMark: "ك", languageLabel: "اللغة",
    setupTitle: "اختر المجلد الجذر للمكتبة", setupDescription: "اختر مجلدًا يحتوي على «管理» و«藏书». يقرأ التطبيق المجموعة فقط، ويحفظ إعدادات المستخدم في مجلد إعدادات النظام، وفهرس البحث في مجلد ذاكرة النظام المؤقتة.",
    chooseLibrary: "اختر المجلد وأنشئ الفهرس", choosingLibrary: "جارٍ إنشاء الفهرس…", setupFirstRun: "اختر مجلد المكتبة قبل الاستخدام الأول.", setupCancelled: "أُلغي الاختيار.", setupFailed: "تعذر إنشاء الفهرس. تحقق من المجلد والإعدادات.", setupConfigFailed: "تعذر قراءة إعدادات المستخدم. اختر مجلد المكتبة مرة أخرى.",
    searchLabel: "البحث في المجموعة", searchPlaceholder: "أدخل العنوان أو المؤلف أو رقم التصنيف أو مسار الملف", searchSubmit: "بحث",
    taxonomy: "التصنيفات", taxonomySubtitle: "إحصاءات المجموعة الحالية", categoryListLabel: "تصنيفات المجموعة", allBooks: "جميع الكتب", categoryHint1: "اختر تصنيفًا لتصفية الكتب", categoryHint2: "يقتصر البحث على التصنيف المحدد",
    localCollection: "المجموعة المحلية", loadingIndex: "جارٍ قراءة الفهرس…", quickSearchAria: "عمليات بحث سريعة", quickSearchLabel: "بحث سريع", quickRedChamber: "حلم الغرفة الحمراء", quickMath: "الرياضيات", quickElectrochemistry: "الكيمياء الكهربائية",
    previousPage: "السابق", nextPage: "التالي", pageStatus: "الصفحة {page} / {pages}",
    indexedLabel: "الكتب المتاحة", matchedLabel: "النتائج المطابقة", shownLabel: "في هذه الصفحة", indexLoading: "جارٍ قراءة الفهرس", indexReady: "الفهرس جاهز", indexUpdated: "تحديث الفهرس {time}",
    changeLibrary: "تغيير المكتبة", aboutLicense: "حول البرنامج والتراخيص", exitApp: "إنهاء", closeDialog: "إغلاق",
    licenseSummary: "الترخيص: MIT + No Capture License (MITNC-1.1، LicenseRef-MITNC-1.1). تعني NC ‏No Capture وليست NonCommercial؛ يجوز للأطراف غير المستثناة الاستخدام التجاري. هذا ترخيص متاح المصدر، وليس ترخيص مصدر مفتوح معتمدًا من OSI أو FSF.",
    licenseWarranty: "يُقدَّم هذا البرنامج «كما هو» دون ضمان في الحدود التي يسمح بها القانون. يتضمن القسم 3 إخلاء الضمان وحدود المسؤولية كاملين.",
    licenseDistribution: "عند النسخ أو التوزيع، يجب الاحتفاظ بحقوق النشر وملف LICENSE الكامل ومعرف SPDX-License-Identifier: LicenseRef-MITNC-1.1 ومعلومات إدارة الحقوق ذات الصلة؛ وتظل Covered Artifacts خاضعة لـ MITNC-1.1. تحتفظ مكونات الجهات الخارجية بتراخيصها.",
    legalSummary: "اقرأ الترخيص الكامل وNOTICE (بالإنجليزية الرسمية)", legalLoading: "جارٍ القراءة…", legalError: "تعذرت قراءة ملفات الترخيص. يتضمن الإصدار الثنائي وحزمة المصدر أيضًا النص الكامل لملفي LICENSE وNOTICE.",
    bookMark: "ك", unknownAuthor: "المؤلف غير مسجل", bookCategory: "التصنيف", formatSize: "الصيغة / الحجم", callNumber: "رقم التصنيف", uncategorized: "غير مصنف", unknownSize: "غير معروف",
    download: "تنزيل", saving: "جارٍ الحفظ…", saved: "تم الحفظ: {path}", saveCancelled: "أُلغي الحفظ.", saveFailed: "تعذر حفظ الملف. حاول مرة أخرى لاحقًا.",
    emptyResults: "لا توجد كتب مطابقة. امسح البحث أو اختر تصنيفًا آخر أو جرّب اسم مؤلف أو رقم تصنيف.", searching: "جارٍ البحث…", searchFailed: "فشل البحث. حاول مرة أخرى لاحقًا.", matchStatus: "{total} نتيجة مطابقة · الصفحة {page}", categoriesUnavailable: "تعذر تحميل التصنيفات. لا يزال بإمكانك البحث في جميع الكتب.", taxonomyUpdateFailed: "تعذر تحديث ملف التصنيف. لا تزال التسميات الصالحة السابقة مستخدمة."
  },
  "fr-FR": {
    appTitle: "Rayon de bibliothèque", appSubtitle: "Bibliothèque locale", brandMark: "L", languageLabel: "Langue",
    setupTitle: "Choisir le dossier racine de la bibliothèque", setupDescription: "Choisissez un dossier contenant « 管理 » et « 藏书 ». L’application lit uniquement la collection. Les réglages sont enregistrés dans le dossier de configuration du système et l’index de recherche dans le dossier de cache du système.",
    chooseLibrary: "Choisir le dossier et créer l’index", choosingLibrary: "Création de l’index…", setupFirstRun: "Choisissez un dossier de bibliothèque avant la première utilisation.", setupCancelled: "Sélection annulée.", setupFailed: "Impossible de créer l’index. Vérifiez le dossier et la configuration.", setupConfigFailed: "Impossible de lire la configuration utilisateur. Choisissez de nouveau le dossier de bibliothèque.",
    searchLabel: "Rechercher dans la collection", searchPlaceholder: "Saisissez un titre, un auteur, une cote ou un chemin de fichier", searchSubmit: "Rechercher",
    taxonomy: "Catégories", taxonomySubtitle: "Statistiques de la collection actuelle", categoryListLabel: "Catégories de la collection", allBooks: "Tous les livres", categoryHint1: "Sélectionnez une catégorie pour filtrer les livres", categoryHint2: "La recherche reste limitée à la catégorie sélectionnée",
    localCollection: "COLLECTION LOCALE", loadingIndex: "Lecture de l’index…", quickSearchAria: "Recherches rapides", quickSearchLabel: "Recherche rapide", quickRedChamber: "Le Rêve dans le pavillon rouge", quickMath: "Mathématiques", quickElectrochemistry: "Électrochimie",
    previousPage: "Précédent", nextPage: "Suivant", pageStatus: "Page {page} / {pages}",
    indexedLabel: "Livres en rayon", matchedLabel: "Résultats", shownLabel: "Sur cette page", indexLoading: "Lecture de l’index", indexReady: "Index prêt", indexUpdated: "Index mis à jour {time}",
    changeLibrary: "Changer de bibliothèque", aboutLicense: "À propos et licences", exitApp: "Quitter", closeDialog: "Fermer",
    licenseSummary: "Licence : MIT + No Capture License (MITNC-1.1, LicenseRef-MITNC-1.1). NC signifie No Capture, et non NonCommercial ; les tiers non exclus peuvent l’utiliser commercialement. Il s’agit d’une licence avec source disponible, et non d’une licence open source reconnue par l’OSI ou la FSF.",
    licenseWarranty: "Ce logiciel est fourni « tel quel », sans garantie dans les limites permises par la loi. La section 3 contient l’exclusion de garantie et la limitation de responsabilité complètes.",
    licenseDistribution: "Lors d’une copie ou distribution, conservez le copyright, le fichier LICENSE complet, SPDX-License-Identifier: LicenseRef-MITNC-1.1 et les informations de gestion des droits associées. Les Covered Artifacts restent sous MITNC-1.1. Les composants tiers conservent leurs propres licences.",
    legalSummary: "Lire la licence complète et le NOTICE (texte officiel en anglais)", legalLoading: "Chargement…", legalError: "Impossible de lire les fichiers de licence. Les textes complets LICENSE et NOTICE accompagnent également les paquets binaire et source.",
    bookMark: "L", unknownAuthor: "Auteur non renseigné", bookCategory: "Catégorie", formatSize: "Format / taille", callNumber: "Cote", uncategorized: "Sans catégorie", unknownSize: "Inconnue",
    download: "Télécharger", saving: "Enregistrement…", saved: "Enregistré : {path}", saveCancelled: "Enregistrement annulé.", saveFailed: "Impossible d’enregistrer le fichier. Réessayez plus tard.",
    emptyResults: "Aucun livre correspondant. Effacez la recherche, choisissez une autre catégorie ou essayez un auteur ou une cote.", searching: "Recherche en cours…", searchFailed: "Échec de la recherche. Réessayez plus tard.", matchStatus: "{total} résultats · Page {page}", categoriesUnavailable: "Impossible de charger les catégories. Vous pouvez toujours rechercher dans tous les livres.", taxonomyUpdateFailed: "Impossible de mettre à jour le fichier de catégories. Les derniers libellés valides restent utilisés."
  },
  "ru-RU": {
    appTitle: "Библиотечная полка", appSubtitle: "Локальная библиотека", brandMark: "К", languageLabel: "Язык",
    setupTitle: "Выберите корневой каталог библиотеки", setupDescription: "Выберите каталог, содержащий «管理» и «藏书». Приложение только читает собрание. Настройки пользователя сохраняются в системном каталоге конфигурации, а поисковый индекс — в системном каталоге кэша.",
    chooseLibrary: "Выбрать каталог и создать индекс", choosingLibrary: "Создание индекса…", setupFirstRun: "Перед первым использованием выберите каталог библиотеки.", setupCancelled: "Выбор отменён.", setupFailed: "Не удалось создать индекс. Проверьте каталог и конфигурацию.", setupConfigFailed: "Не удалось прочитать конфигурацию пользователя. Снова выберите каталог библиотеки.",
    searchLabel: "Поиск по собранию", searchPlaceholder: "Введите название, автора, шифр или путь к файлу", searchSubmit: "Найти",
    taxonomy: "Категории", taxonomySubtitle: "Статистика текущего собрания", categoryListLabel: "Категории собрания", allBooks: "Все книги", categoryHint1: "Выберите категорию для фильтрации книг", categoryHint2: "Поиск выполняется только в выбранной категории",
    localCollection: "ЛОКАЛЬНОЕ СОБРАНИЕ", loadingIndex: "Чтение индекса…", quickSearchAria: "Быстрый поиск", quickSearchLabel: "Быстрый поиск", quickRedChamber: "Сон в красном тереме", quickMath: "Математика", quickElectrochemistry: "Электрохимия",
    previousPage: "Назад", nextPage: "Вперёд", pageStatus: "Страница {page} / {pages}",
    indexedLabel: "Книг на полках", matchedLabel: "Совпадения", shownLabel: "На этой странице", indexLoading: "Чтение индекса", indexReady: "Индекс готов", indexUpdated: "Индекс обновлён {time}",
    changeLibrary: "Сменить библиотеку", aboutLicense: "О программе и лицензиях", exitApp: "Выйти", closeDialog: "Закрыть",
    licenseSummary: "Лицензия: MIT + No Capture License (MITNC-1.1, LicenseRef-MITNC-1.1). NC означает No Capture, а не NonCommercial; лица вне списка исключений могут использовать программу коммерчески. Это лицензия с доступным исходным кодом, а не лицензия открытого ПО, признанная OSI или FSF.",
    licenseWarranty: "Программа предоставляется «как есть», без гарантий в пределах, разрешённых законом. Раздел 3 содержит полный отказ от гарантий и ограничение ответственности.",
    licenseDistribution: "При копировании или распространении сохраняйте авторские права, полный LICENSE, SPDX-License-Identifier: LicenseRef-MITNC-1.1 и связанные сведения об управлении правами. Covered Artifacts остаются под MITNC-1.1. Сторонние компоненты сохраняют собственные лицензии.",
    legalSummary: "Прочитать полную лицензию и NOTICE (официальный текст на английском)", legalLoading: "Загрузка…", legalError: "Не удалось прочитать файлы лицензии. Полные тексты LICENSE и NOTICE также входят в двоичный пакет и пакет с исходным кодом.",
    bookMark: "К", unknownAuthor: "Автор не указан", bookCategory: "Категория", formatSize: "Формат / размер", callNumber: "Шифр", uncategorized: "Без категории", unknownSize: "Неизвестно",
    download: "Скачать", saving: "Сохранение…", saved: "Сохранено: {path}", saveCancelled: "Сохранение отменено.", saveFailed: "Не удалось сохранить файл. Повторите попытку позже.",
    emptyResults: "Подходящих книг не найдено. Очистите поиск, выберите другую категорию или попробуйте ввести автора либо шифр.", searching: "Поиск…", searchFailed: "Ошибка поиска. Повторите попытку позже.", matchStatus: "Совпадений: {total} · Страница {page}", categoriesUnavailable: "Не удалось загрузить категории. Поиск по всем книгам по-прежнему доступен.", taxonomyUpdateFailed: "Не удалось обновить файл категорий. Используются последние действительные названия."
  },
  "es-ES": {
    appTitle: "Estantería bibliotecaria", appSubtitle: "Biblioteca local", brandMark: "L", languageLabel: "Idioma",
    setupTitle: "Elige la carpeta raíz de la biblioteca", setupDescription: "Elige una carpeta que contenga «管理» y «藏书». La aplicación solo lee la colección. Los ajustes se guardan en la carpeta de configuración del sistema y el índice de búsqueda en la carpeta de caché del sistema.",
    chooseLibrary: "Elegir carpeta y crear el índice", choosingLibrary: "Creando el índice…", setupFirstRun: "Elige una carpeta de biblioteca antes del primer uso.", setupCancelled: "Selección cancelada.", setupFailed: "No se pudo crear el índice. Comprueba la carpeta y la configuración.", setupConfigFailed: "No se pudo leer la configuración del usuario. Vuelve a elegir la carpeta de la biblioteca.",
    searchLabel: "Buscar en la colección", searchPlaceholder: "Introduce un título, autor, signatura o ruta de archivo", searchSubmit: "Buscar",
    taxonomy: "Categorías", taxonomySubtitle: "Recuentos de la colección actual", categoryListLabel: "Categorías de la colección", allBooks: "Todos los libros", categoryHint1: "Selecciona una categoría para filtrar los libros", categoryHint2: "Las búsquedas se limitan a la categoría seleccionada",
    localCollection: "COLECCIÓN LOCAL", loadingIndex: "Leyendo el índice…", quickSearchAria: "Búsquedas rápidas", quickSearchLabel: "Búsqueda rápida", quickRedChamber: "Sueño en el pabellón rojo", quickMath: "Matemáticas", quickElectrochemistry: "Electroquímica",
    previousPage: "Anterior", nextPage: "Siguiente", pageStatus: "Página {page} / {pages}",
    indexedLabel: "Libros disponibles", matchedLabel: "Coincidencias", shownLabel: "En esta página", indexLoading: "Leyendo el índice", indexReady: "Índice listo", indexUpdated: "Índice actualizado {time}",
    changeLibrary: "Cambiar biblioteca", aboutLicense: "Acerca de y licencias", exitApp: "Salir", closeDialog: "Cerrar",
    licenseSummary: "Licencia: MIT + No Capture License (MITNC-1.1, LicenseRef-MITNC-1.1). NC significa No Capture, no NonCommercial; quienes no estén excluidos pueden usarla comercialmente. Es una licencia de código fuente disponible, no una licencia de código abierto reconocida por OSI o FSF.",
    licenseWarranty: "Este software se proporciona «tal cual», sin garantía en la medida permitida por la ley. La sección 3 contiene la exención de garantía y la limitación de responsabilidad completas.",
    licenseDistribution: "Al copiar o distribuir, conserva el copyright, el archivo LICENSE completo, SPDX-License-Identifier: LicenseRef-MITNC-1.1 y la información relacionada de gestión de derechos. Los Covered Artifacts siguen bajo MITNC-1.1. Los componentes de terceros conservan sus propias licencias.",
    legalSummary: "Leer la licencia completa y NOTICE (texto oficial en inglés)", legalLoading: "Cargando…", legalError: "No se pudieron leer los archivos de licencia. Los textos completos LICENSE y NOTICE también se incluyen con los paquetes binario y de código fuente.",
    bookMark: "L", unknownAuthor: "Autor no registrado", bookCategory: "Categoría", formatSize: "Formato / tamaño", callNumber: "Signatura", uncategorized: "Sin categoría", unknownSize: "Desconocido",
    download: "Descargar", saving: "Guardando…", saved: "Guardado: {path}", saveCancelled: "Guardado cancelado.", saveFailed: "No se pudo guardar el archivo. Inténtalo de nuevo más tarde.",
    emptyResults: "No hay libros coincidentes. Borra la búsqueda, elige otra categoría o prueba con un autor o una signatura.", searching: "Buscando…", searchFailed: "La búsqueda falló. Inténtalo de nuevo más tarde.", matchStatus: "{total} coincidencias · Página {page}", categoriesUnavailable: "No se pudieron cargar las categorías. Aún puedes buscar en todos los libros.", taxonomyUpdateFailed: "No se pudo actualizar el archivo de categorías. Se siguen usando las últimas etiquetas válidas."
  }
};

function normalizeLanguage(value) {
  if (typeof value !== "string") return "";
  const normalized = value.trim().replaceAll("_", "-").toLowerCase();
  if (!normalized) return "";
  const exact = SUPPORTED_LANGUAGES.find((language) => language.toLowerCase() === normalized);
  if (exact) return exact;
  const base = normalized.split("-")[0];
  return SUPPORTED_LANGUAGES.find((language) => language.toLowerCase().startsWith(base + "-")) || "";
}
function languageDirection(language) {
  return normalizeLanguage(language) === "ar-SA" ? "rtl" : "ltr";
}
function localizedCategoryLabel(labels, fallback, currentLanguage) {
  if (!labels || typeof labels !== "object") return fallback || "";
  const wanted = normalizeLanguage(currentLanguage).toLowerCase();
  const key = Object.keys(labels).find((candidate) => candidate.toLowerCase() === wanted);
  return (key ? labels[key] : "") || fallback || "";
}
function translate(language, key, values = {}) {
  const current = normalizeLanguage(language) || "zh-CN";
  const template = LANGUAGES[current][key] ?? LANGUAGES["zh-CN"][key] ?? key;
  return template.replace(/\{([a-zA-Z]+)\}/g, (_, name) => String(values[name] ?? ""));
}
function resolveInitialLanguage(storedValue, browserLocales) {
  const stored = normalizeLanguage(storedValue);
  if (stored) return stored;
  for (const locale of browserLocales || []) {
    const supported = normalizeLanguage(locale);
    if (supported) return supported;
  }
  return "zh-CN";
}
// END I18N

const $ = (selector) => document.querySelector(selector);
const desktopApp = window.go?.main?.DesktopApp;
const LANGUAGE_STORAGE_KEY = "whale-library.language";
let storedLanguage = "";
try { storedLanguage = localStorage.getItem(LANGUAGE_STORAGE_KEY) || ""; } catch (_) { /* Storage may be unavailable in a restricted webview. */ }
const browserLocales = Array.isArray(navigator.languages) && navigator.languages.length ? navigator.languages : [navigator.language];
const state = {
  language: resolveInitialLanguage(storedLanguage, browserLocales),
  q: "", category: "", offset: 0, limit: 40, total: 0, indexed: 0, shown: 0,
  updated: "", taxonomy: "", taxonomyRevision: "", taxonomyWarning: "", categoriesIndexUpdated: "", categories: null, books: null,
  version: 0, controller: null, message: { key: "loadingIndex" }, indexMessage: { key: "indexLoading" },
  setupMessage: null, setupBusy: false, legalStatus: "idle", legalText: "", saving: new Set()
};
function t(key, values = {}) { return translate(state.language, key, values); }
function number(value) { return new Intl.NumberFormat(state.language).format(value || 0); }
function bytes(value) {
  if (!Number.isFinite(value)) return t("unknownSize");
  const units = ["B", "KB", "MB", "GB"];
  let n = value, i = 0;
  while (n >= 1024 && i < units.length - 1) { n /= 1024; i++; }
  return new Intl.NumberFormat(state.language, { minimumFractionDigits: 0, maximumFractionDigits: i ? 1 : 0 }).format(n) + " " + units[i];
}
function element(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}
async function saveBook(book) {
  if (state.saving.has(book.id)) return;
  state.saving.add(book.id);
  renderBooks();
  try {
    const result = await desktopApp.SaveBook(book.id);
    if (result.status === "saved") setMessage("saved", { path: result.path });
    else if (result.status === "cancelled") setMessage("saveCancelled");
    else setMessage("saveFailed");
  } catch (_) {
    setMessage("saveFailed");
  } finally {
    state.saving.delete(book.id);
    renderBooks();
  }
}
function renderBooks() {
  if (state.books === null) return;
  const fragment = document.createDocumentFragment();
  for (const book of state.books) {
    const article = element("article", "book");
    const mark = element("div", "book-mark", t("bookMark"));
    const main = element("div", "book-main");
    main.append(element("h3", "", book.title));
    const details = [book.author || t("unknownAuthor"), book.language].filter(Boolean).join(" · ");
    main.append(element("p", "author", details));
    main.append(element("p", "path", book.path));
    const classification = element("div", "book-field");
    const category = localizedCategoryLabel(book.category_labels, book.category, state.language) || t("uncategorized");
    classification.append(element("small", "", t("bookCategory")), element("span", "", category));
    const format = element("div", "book-field");
    const formatName = String(book.format || "").toUpperCase();
    const formatDetails = (formatName ? formatName + " · " : "") + bytes(book.size);
    format.append(element("small", "", t("formatSize")), element("span", "", formatDetails));
    const code = element("div", "book-field");
    code.append(element("small", "", t("callNumber")), element("span", "code", book.code || "—"));
    const busy = state.saving.has(book.id);
    const download = element("a", "download", busy ? t("saving") : t("download"));
    download.href = "/api/file?id=" + encodeURIComponent(book.id);
    download.setAttribute("download", "");
    if (desktopApp?.SaveBook) {
      download.href = "#";
      download.removeAttribute("download");
      download.dataset.busy = busy ? "1" : "0";
      if (busy) download.setAttribute("aria-disabled", "true");
      download.addEventListener("click", (event) => {
        event.preventDefault();
        saveBook(book);
      });
    }
    const fields = element("div", "book-fields");
    fields.append(classification, format, code);
    article.append(mark, main, fields, download);
    fragment.append(article);
  }
  if (!state.books.length) fragment.append(element("div", "empty", t("emptyResults")));
  $("#bookList").replaceChildren(fragment);
  $("#bookList").setAttribute("aria-busy", "false");
}
function renderPagination() {
  const page = Math.floor(state.offset / state.limit) + 1;
  const pages = Math.max(1, Math.ceil(state.total / state.limit));
  $("#pageNumber").textContent = t("pageStatus", { page: number(page), pages: number(pages) });
  $("#previous").disabled = state.offset === 0;
  $("#next").disabled = state.offset + state.limit >= state.total;
}
function renderTaxonomy() {
  $("#taxonomyTitle").textContent = state.taxonomy || t("taxonomy");
}
function renderCatalogTitle() {
  if (!state.category) {
    $("#catalogTitle").textContent = t("allBooks");
    return;
  }
  const item = state.categories?.find((entry) => entry.name === state.category);
  $("#catalogTitle").textContent = item ? localizedCategoryLabel(item.labels, item.name, state.language) : state.category;
}
function renderCategories() {
  if (state.categories === null) return;
  const nav = $("#categoryList");
  const fragment = document.createDocumentFragment();
  for (const item of [{ name: "", count: null }, ...state.categories]) {
    const label = item.name ? localizedCategoryLabel(item.labels, item.name, state.language) : t("allBooks");
    const button = element("button", item.name === state.category ? "active" : "", label);
    button.dataset.category = item.name;
    if (item.count !== null) button.append(element("small", "", number(item.count)));
    button.addEventListener("click", () => {
      state.category = item.name;
      renderCategories();
      search(state.q, 0);
    });
    fragment.append(button);
  }
  nav.replaceChildren(fragment);
}
function renderStatus() {
  const loaded = state.books !== null;
  $("#indexed").textContent = loaded ? number(state.indexed) : "—";
  $("#total").textContent = loaded ? number(state.total) : "—";
  $("#shown").textContent = loaded ? number(state.shown) : "—";
  const values = state.indexMessage.key === "indexUpdated" ? { time: new Date(state.updated).toLocaleString(state.language) } : state.indexMessage.values;
  $("#indexTime").textContent = t(state.indexMessage.key, values);
}
function renderMessage() {
  const values = state.message.key === "matchStatus"
    ? { total: number(state.total), page: number(Math.floor(state.offset / state.limit) + 1) }
    : state.message.values;
  $("#message").textContent = (state.taxonomyWarning ? t("taxonomyUpdateFailed") + " · " : "") + t(state.message.key, values);
  $("#message").title = state.taxonomyWarning || "";
}
function setMessage(key, values = {}) {
  state.message = { key, values };
  renderMessage();
}
function renderSetup() {
  $("#setupMessage").textContent = state.setupMessage ? t(state.setupMessage.key) : "";
  $("#chooseLibrary").disabled = state.setupBusy;
  $("#chooseLibrary").textContent = t(state.setupBusy ? "choosingLibrary" : "chooseLibrary");
}
function renderLegal() {
  if (state.legalStatus === "ready") $("#licenseText").textContent = state.legalText;
  else $("#licenseText").textContent = t(state.legalStatus === "failed" ? "legalError" : "legalLoading");
}
function applyLanguage(language, persist = true) {
  state.language = normalizeLanguage(language) || "zh-CN";
  document.documentElement.lang = state.language;
  document.documentElement.dir = languageDirection(state.language);
  $("#languageSelector").value = state.language;
  document.title = t("appTitle");
  document.querySelectorAll("[data-i18n]").forEach((node) => { node.textContent = t(node.dataset.i18n); });
  document.querySelectorAll("[data-i18n-placeholder]").forEach((node) => node.setAttribute("placeholder", t(node.dataset.i18nPlaceholder)));
  document.querySelectorAll("[data-i18n-aria-label]").forEach((node) => node.setAttribute("aria-label", t(node.dataset.i18nAriaLabel)));
  if (persist) {
    try { localStorage.setItem(LANGUAGE_STORAGE_KEY, state.language); } catch (_) { /* Keep the in-memory choice when storage is unavailable. */ }
  }
  renderTaxonomy();
  renderCatalogTitle();
  renderCategories();
  renderBooks();
  renderPagination();
  renderStatus();
  renderMessage();
  renderSetup();
  renderLegal();
}
async function loadCategories(expectedRevision) {
  try {
    const response = await fetch("/api/categories");
    if (!response.ok) throw new Error("categories unavailable");
    const data = await response.json();
    if (expectedRevision !== state.taxonomyRevision || (data.taxonomy_revision && data.taxonomy_revision !== expectedRevision)) return false;
    state.categories = Array.isArray(data.items) ? data.items : [];
    if (typeof data.taxonomy === "string") state.taxonomy = data.taxonomy;
    state.taxonomyWarning = typeof data.taxonomy_error === "string" ? data.taxonomy_error : "";
    renderTaxonomy();
    renderCatalogTitle();
    renderCategories();
    renderMessage();
    return true;
  } catch (_) {
    if (expectedRevision === state.taxonomyRevision) setMessage("categoriesUnavailable");
    return false;
  }
}
async function search(query, offset = 0) {
  const version = ++state.version;
  if (state.controller) state.controller.abort();
  state.controller = new AbortController();
  state.q = query.trim();
  state.offset = offset;
  setMessage("searching");
  renderCatalogTitle();
  $("#bookList").setAttribute("aria-busy", "true");
  try {
    const params = new URLSearchParams({ q: state.q, category: state.category, limit: state.limit, offset: state.offset });
    const response = await fetch("/api/search?" + params, { signal: state.controller.signal });
    const data = await response.json();
    if (!response.ok) throw new Error("search unavailable");
    if (version !== state.version) return;
    state.books = Array.isArray(data.items) ? data.items : [];
    state.total = Number(data.total) || 0;
    state.indexed = Number(data.indexed) || 0;
    state.shown = state.books.length;
    state.updated = typeof data.updated === "string" ? data.updated : "";
    state.taxonomy = typeof data.taxonomy === "string" ? data.taxonomy : "";
    const taxonomyRevision = typeof data.taxonomy_revision === "string" ? data.taxonomy_revision : "";
    const reloadCategories = state.categories === null || state.taxonomyRevision !== taxonomyRevision || state.categoriesIndexUpdated !== state.updated;
    state.taxonomyRevision = taxonomyRevision;
    state.taxonomyWarning = typeof data.taxonomy_error === "string" ? data.taxonomy_error : "";
    state.message = { key: "matchStatus" };
    const updated = state.updated ? new Date(state.updated) : null;
    state.indexMessage = updated && !Number.isNaN(updated.getTime())
      ? { key: "indexUpdated" }
      : { key: "indexReady" };
    renderTaxonomy();
    renderCatalogTitle();
    renderBooks();
    renderPagination();
    renderStatus();
    renderMessage();
    if (reloadCategories && await loadCategories(taxonomyRevision)) {
      if (version !== state.version) return;
      state.categoriesIndexUpdated = state.updated;
    }
    document.querySelector(".content").scrollTo({ top: 0, behavior: "instant" });
  } catch (error) {
    if (version !== state.version || error.name === "AbortError") return;
    setMessage("searchFailed");
    $("#bookList").setAttribute("aria-busy", "false");
  }
}
$("#searchForm").addEventListener("submit", (event) => { event.preventDefault(); search($("#query").value, 0); });
$("#languageSelector").addEventListener("change", (event) => applyLanguage(event.target.value));
document.querySelectorAll("[data-query]").forEach((button) => button.addEventListener("click", () => {
  state.category = "";
  $("#query").value = button.dataset.query;
  renderCategories();
  search(button.dataset.query, 0);
}));
$("#previous").addEventListener("click", () => search(state.q, Math.max(0, state.offset - state.limit)));
$("#next").addEventListener("click", () => search(state.q, state.offset + state.limit));
document.addEventListener("keydown", (event) => { if ((event.ctrlKey || event.metaKey) && event.key === "/") { event.preventDefault(); $("#query").focus(); } });
let legalTextPromise;
function loadLegalText() {
  if (!legalTextPromise) {
    legalTextPromise = Promise.all(["/license.txt", "/notice.txt"].map(async (path) => {
      const response = await fetch(path);
      if (!response.ok) throw new Error("license unavailable");
      return response.text();
    })).then(([license, notice]) => license + "\n\n===== NOTICE =====\n\n" + notice);
  }
  return legalTextPromise;
}
$("#aboutApp").addEventListener("click", async () => {
  $("#aboutDialog").showModal();
  if (state.legalStatus !== "ready") {
    state.legalStatus = "loading";
    renderLegal();
  }
  try {
    state.legalText = await loadLegalText();
    state.legalStatus = "ready";
  } catch (_) {
    state.legalStatus = "failed";
  }
  renderLegal();
});
$("#closeAbout").addEventListener("click", () => $("#aboutDialog").close());
$("#aboutDialog").addEventListener("click", (event) => { if (event.target === $("#aboutDialog")) $("#aboutDialog").close(); });
async function loadLibrary() {
  await search("");
}
function showSetup(messageKey = "") {
  $("#librarySetup").hidden = false;
  state.setupMessage = messageKey ? { key: messageKey } : null;
  renderSetup();
}
applyLanguage(state.language, false);
if (desktopApp?.Quit) {
  $("#exitApp").hidden = false;
  $("#exitApp").addEventListener("click", () => desktopApp.Quit());
  $("#changeLibrary").hidden = false;
  $("#changeLibrary").addEventListener("click", () => showSetup());
}
if (desktopApp?.LibraryStatus && desktopApp?.ChooseLibrary) {
  $("#chooseLibrary").addEventListener("click", async () => {
    state.setupBusy = true;
    renderSetup();
    try {
      const status = await desktopApp.ChooseLibrary();
      if (status.ready) {
        $("#librarySetup").hidden = true;
        await loadLibrary();
      } else {
        showSetup(status.message ? "setupFailed" : "setupCancelled");
      }
    } catch (_) {
      showSetup("setupFailed");
    } finally {
      state.setupBusy = false;
      renderSetup();
    }
  });
  desktopApp.LibraryStatus().then((status) => {
    if (status.ready) { loadLibrary(); return; }
    showSetup(status.message ? "setupConfigFailed" : "setupFirstRun");
  }).catch(() => showSetup("setupConfigFailed"));
} else {
  loadLibrary();
}
