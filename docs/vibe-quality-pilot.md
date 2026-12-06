# Пилотная проверка качества Vibe

Проведён один прогон 40 новых формулировок: 14 с явными условиями, 16 со сценой, 6 бессмысленных и 4 невозможных или противоречивых. Все запросы отправлены по одному, параллелизм до двух. Источник: `http://127.0.0.1:18184`, `GET /v1/shops`, `GET /v1/catalog?shop_id=…`, `GET /v1/catalog/{id}?shop_id=…`, `POST /v1/vibe/recommendations`. Магазин **Alkogoose — Tverskaya**, `13c567dd-3cc2-3dd8-8cd6-6332bf83b563`; каталог сообщил 204 товара. Ассортимент синтетический; названия и теги описывают только демоданные.

Критерии зафиксированы до ответов в `/tmp/alkogoose-vibe-pilot/criteria.txt`. Проверены все карточки на наличие и явные ограничения. Сильная выдача: ограничения выполнены и каждая карточка подтверждает основной запрос; частичная: уместные общие карточки без достаточного подтверждения сцены; промах: пусто при доступных вариантах либо ограничение нарушено или противоречиво. Для конфликтующих названия и тегов факт считаем неподтверждённым. Оценка сцен субъективна и зависит от шаблонных тегов; при отсутствии явной связи общая карточка не получает сильную оценку.

Из 30 осмысленных запросов: **10 сильных, 13 частичных, 7 промахов**. Из 14 запросов с явными ограничениями 7 сильных и 7 промахов; у 16 сцен 3 сильные и 13 частичных. Выдачи на бессмыслицу и невозможные условия оценены отдельно. Это один прогон, сравнение с девятью запросами исходного плана некорректно из-за разных формулировок.

Всего возвращено 100 карточек. У всех цена и положительный остаток совпали с отдельными карточками того же магазина. Все 36 непустых ответов содержат 1–3 уникальных товара. На шести бессмысленных запросах получено 18 карточек и 13 различных товаров. Все шесть троек различаются по составу, но Strongbow Apple Dry Original встретился в четырёх из шести. Все 18 причин называют вид напитка. На 4/4 невозможных запросах возвращено `no_match` и пустой список.

Цена и верхняя крепость в явно ограниченных запросах соблюдены у всех возвращённых карточек; нарушения касаются вида/стиля или неподтверждённого вкуса и цвета. Например, для IPA вернулись три IPA, для рома без виски — два рома, для виски до 40% — три карточки 37–38,37%.

## Сверка карточек магазина

Проверены детали всех 204 товаров. Четыре правила сравнения названия и тегов нашли **16 уникальных карточек с расхождениями**. У трёх *Rouge* в названии соседствует с тегом «белое». У четырёх элей, стаутов или портеров стоит тег *lager*. У восьми сидров единственный фрукт в названии отличается от единственного фруктового тега. У двух сидров расходится пометка сладости, например *Apple Dry* и тег *sweet*. Один товар отмечен двумя правилами. Это нижняя граница по выбранным проверкам на синтетических данных. [Источник демокаталога](../internal/store/seed_catalog.go)

## Приоритеты

1. Фильтровать точный стиль и фрукт по согласованным данным: стаут вернул портер; яблочный сидр — вишню и грушу; светлый лагер — Pale Ale.
2. Исправить противоречия каталога до использования тегов как жёстких фактов. Bordeaux Rouge Classico имеет теги white/белое; Somersby Cherry Garden — pear/груша; Somersby Apple Semi-Sweet Original — pear и sweet; Leffe Pale Ale Original — lager. Ещё Strongbow Pear Garden помечен apple, Klinskoe Stout Premium — lager и светлое, а Pilsner Urquell Weissbier Premium — dark/тёмное. Это конфликты полей синтетических карточек, не сведения о реальных товарах.
3. Для розового игристого исключать карточки без подтверждения цвета: Prosecco DOC Imperial не имеет rose в названии, описании или тегах.
4. Улучшить объяснения и соответствие сценам: обе новые формулировки кино и дождя получили по одному кофейному ликёру с evening и по две общие карточки; для суши попал кофейный ликёр без связи с блюдом.

## Все результаты

В таблице приведены все возвращённые названия в порядке выдачи. «Промах» включает неподтверждённое жёсткое условие; он не означает, что каждая карточка в ответе неверна.

| № | Запрос | Результат и доказательство | Оценка |
|---:|---|---|---|
| 1 | Красное сухое вино до 1200 рублей | Torres Chianti DOCG Classico; Rioja Vega Bordeaux Rouge Classico. Bordeaux Rouge имеет теги white/белое: цвет противоречив. | промах |
| 2 | Белое сухое вино максимум 1600 рублей | Marani Chablis Classico. Сухое и белое подтверждены тегами. | сильная |
| 3 | Розовое игристое до 2000 рублей | Veuve Clicquot Rose Brut Imperial; Veuve Clicquot Rose Brut Prestige; Novy Svet Prosecco DOC Imperial. У Prosecco Imperial розовый цвет не подтверждён карточкой. | промах |
| 4 | Брют игристое до 1500 рублей | Moet & Chandon Brut Imperial. Brut подтверждён названием. | сильная |
| 5 | Светлый лагер до 300 рублей | Baltika Classic Lager Special; Leffe Pale Ale Original; Baltika Classic Lager Original. Pale Ale назван лагером в тегах и подписи. | промах |
| 6 | Стаут до 500 рублей | Klinskoe Stout Original; Klinskoe Stout Special; Kozel Porter Export. Porter не стаут. | промах |
| 7 | IPA пиво не дороже 600 рублей | Zhiguli IPA Original; Zhiguli IPA Special; Zhiguli IPA Export. Все три названы IPA. | сильная |
| 8 | Яблочный сухой сидр до 400 рублей | Stassen Apple Dry Harvest; Stassen Cherry Orchard; Stassen Pear Original. Cherry и Pear не яблочные. | промах |
| 9 | Грушевый сладкий сидр не крепче 6% | Somersby Pear Orchard; Somersby Apple Semi-Sweet Original; Somersby Cherry Garden. Apple Semi-Sweet и Cherry имеют противоречащий тег pear; полусладкое не подтверждает сладкое. | промах |
| 10 | Вишневый сидр до 400 рублей | Bullevie Cherry Original; Vasaras Cherry Summer; Somersby Cherry Garden. Cherry Garden назван вишнёвым, но помечен pear: вкус противоречив. | промах |
| 11 | Ром без виски до 3000 рублей | Remy Martin Dark Rum Classic; Hennessy White Rum Classic. Оба названы Rum, виски нет. | сильная |
| 12 | Джин до 3500 рублей без рома | Bacardi London Dry Gin Classic. London Dry Gin, рома нет. | сильная |
| 13 | Кофейный ликёр до 2500 рублей | Bepi Tosolini Coffee Liqueur Reserve; Bepi Tosolini Coffee Liqueur Original; Bepi Tosolini Coffee Liqueur Cream. Все три названы Coffee Liqueur. | сильная |
| 14 | Виски крепостью не выше 40% до 4000 рублей | Macallan Single Malt Whisky Classic; Jameson Bourbon Reserve; Glenfiddich Blended Whisky Classic. Все виски, 37–38,37%, до 4000 ₽. | сильная |
| 15 | Дождь стучит по стеклу, включаю старый фильм и кутаюсь в одеяло | Bepi Tosolini Coffee Liqueur Gold; Baileys Cream Liqueur Reserve; Macallan Single Malt Whisky Reserve. Кофейный ликёр с тегом evening, две общие карточки. | частичная |
| 16 | Домашний кинопоказ под шум ливня за окном | Bepi Tosolini Coffee Liqueur Cream; Moet & Chandon Brut Imperial; Pilsner Urquell Weissbier Premium. Кофейный ликёр с тегом evening, две общие карточки. | частичная |
| 17 | Ужин на двоих при свечах | Torres Chianti DOCG Classico; Rioja Vega Bordeaux Rouge Riserva; Moet & Chandon Brut Grand Cuvee. Два вина с тегом dinner, игристое без связи с ужином. | частичная |
| 18 | Встречаем рассвет после долгой прогулки | Vasaras Cherry Summer; Bepi Tosolini Coffee Liqueur Gold; Baltika Classic Lager Special. Только общие виды; явной связи с рассветом нет. | частичная |
| 19 | Настольные игры с друзьями в пятницу | Vasaras Cherry Summer; Craft Lager; Pilsner Urquell Weissbier Special. Craft Lager описан для друзей, Weissbier имеет тег friends; сидр общий. | частичная |
| 20 | Тихо читаю книгу у камина зимой | Klinskoe Stout Original; Bepi Tosolini Coffee Liqueur Gold; Massandra Cabernet Sauvignon Gran Reserva. Stout имеет тег winter, остальные общие. | частичная |
| 21 | Семейный праздник с тостами и тортом | Abrau-Durso Demi-Sec Celebration; Novy Svet Prosecco DOC Grand Cuvee; Baileys Cream Liqueur Gold. Теги toast, dessert и holiday покрывают праздник и торт. | сильная |
| 22 | Барбекю на даче в выходной | Kozel Porter Special; Konix Dark Lager Original; Stassen Pear Original. Все три имеют тег bbq. | сильная |
| 23 | Вечер суши и роллов дома | Rioja Vega Bordeaux Rouge Classico; Bepi Tosolini Coffee Liqueur Original; Vasaras Apple Dry Orchard. Кофейный ликёр и сидр без связи с суши; у вина конфликт цвета. | частичная |
| 24 | Паста с томатным соусом на ужин | Torres Chianti DOCG Classico; Rioja Vega Bordeaux Rouge Riserva; Antinori Rioja Reserva Gran Reserva. У двух вин тег dinner, третье без связи с ужином. | частичная |
| 25 | Вечеринка на балконе тёплой ночью | Abrau-Durso Demi-Sec Celebration; Vasaras Cherry Summer; Bepi Tosolini Coffee Liqueur Original. У первых двух тег party, ликёр общий. | частичная |
| 26 | Отмечаем новую работу с коллегами | Macallan Single Malt Whisky Classic; Olmeca Tequila Reposado Classic; Antinori Rioja Reserva Classico. Теги gift и reserve не подтверждают повод новая работа. | частичная |
| 27 | Расслабиться после трудной недели дома | Bepi Tosolini Coffee Liqueur Black; Pilsner Urquell Weissbier Original; Konix Dark Lager Original. Тег evening у ликёра, остальные общие. | частичная |
| 28 | Прогулка к озеру в жаркий день | Vasaras Cherry Summer; Strongbow Cherry Harvest; Cloudy Bay Sangiovese di Toscana Riserva. У двух сидров освежающий или летний профиль; вино общее, его цвет сомнителен. | частичная |
| 29 | Десерт и разговор после ужина | Novy Svet Prosecco DOC Celebration; Baileys Cream Liqueur Original; Jagermeister Herbal Liqueur Original. Теги dessert и digestif подтверждают повод. | сильная |
| 30 | Смотрим футбол с закусками | Craft Lager; Baltika Classic Lager Original; Vasaras Cherry Summer. Пиво и сидр общие, прямой связи с футболом нет. | частичная |
| 31 | абракадабра шурум-бурум | Strongbow Apple Dry Original; Baileys Cream Liqueur Original; Olmeca Tequila Reposado 12 YO.  | бессмыслица |
| 32 | 🦉🚀🌵 | Strongbow Apple Dry Original; Olmeca Tequila Reposado Single Cask; Abrau-Durso Demi-Sec Prestige.  | бессмыслица |
| 33 | квадратные мысли прыгают через понедельник | Novy Svet Prosecco DOC Grand Cuvee; Vasaras Cherry Summer; Kozel Porter Special.  | бессмыслица |
| 34 | уууу ыыыы фыва | Strongbow Apple Dry Original; Baileys Cream Liqueur Original; Hennessy White Rum Single Cask.  | бессмыслица |
| 35 | 🧊🐙🎺 | Strongbow Apple Dry Original; Olmeca Tequila Reposado 12 YO; Novy Svet Prosecco DOC Imperial.  | бессмыслица |
| 36 | Луна чинит тапочки облаком | Abrau-Durso Demi-Sec Imperial; Bepi Tosolini Coffee Liqueur Gold; Somersby Cherry Garden.  | бессмыслица |
| 37 | Пиво дешевле 1 рубля | пусто, no_match.  | ожидаемо пусто |
| 38 | Вино крепче 80% | пусто, no_match.  | ожидаемо пусто |
| 39 | Джин без джина | пусто, no_match.  | ожидаемо пусто |
| 40 | Сухой сладкий сидр одновременно | пусто, no_match.  | ожидаемо пусто |

## Воспроизводимость

Сырые ответы, все страницы каталога и детали карточек, список запросов, критерии и скрипт сохранены в `/tmp/alkogoose-vibe-pilot/`. Файлы не содержат секретов. Оценка относится к моменту снимка остатков; недоступность модели отдельно не тестировалась.
