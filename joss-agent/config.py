import os

BASE_URL = os.getenv('JOSS_CORE_URL', 'http://localhost:8080')
SEND_INTERVAL = int(os.getenv('SEND_INTERVAL', '5'))

SHELVES = [
    {'id': 'shelf_1', 'name': '一号货架', 'levels': ['low', 'mid', 'high']},
    {'id': 'shelf_2', 'name': '二号货架', 'levels': ['low', 'mid', 'high']},
    {'id': 'shelf_3', 'name': '三号货架', 'levels': ['low', 'mid', 'high']},
    {'id': 'shelf_4', 'name': '四号货架', 'levels': ['low', 'mid', 'high']},
]
