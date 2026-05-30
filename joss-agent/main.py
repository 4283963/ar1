import time
import requests
import logging
from sensor import HumiditySensor
from config import BASE_URL, SEND_INTERVAL, SHELVES

logging.basicConfig(
    level=logging.INFO,
    format='%(asctime)s - %(levelname)s - %(message)s'
)
logger = logging.getLogger(__name__)

fan_status = {}
safe_threshold = 60.0


def init_sensors():
    sensors = []
    for shelf in SHELVES:
        for level in shelf['levels']:
            sensor = HumiditySensor(shelf['id'], level)
            sensors.append((shelf['name'], sensor))
    return sensors


def process_fan_commands(response_data):
    global safe_threshold
    fan_commands = response_data.get('fanCommands', {})
    safe_threshold = response_data.get('safeThreshold', 60.0)

    for shelf_id, command in fan_commands.items():
        if isinstance(command, dict):
            fan_on = command.get('fanOn', False)
            manual_mode = command.get('manualMode', False)
            shelf_name = command.get('shelfName', shelf_id)
        else:
            fan_on = True
            manual_mode = True
            shelf_name = shelf_id

        current_status = fan_status.get(shelf_id, {'fanOn': False, 'shelfName': shelf_name})

        if fan_on and not current_status['fanOn']:
            print("\n" + "="*60)
            print(f"  🔌 [{shelf_name}] 排风扇已启动，开始加速空气对流")
            print(f"  🎯 目标：将湿度降到 {safe_threshold}% 以下")
            print("="*60 + "\n")
            logger.info(f"[{shelf_name}] FAN STARTED - 排风扇已启动")

        fan_status[shelf_id] = {
            'fanOn': fan_on,
            'manualMode': manual_mode,
            'shelfName': shelf_name,
            'lastUpdate': time.time()
        }

    for shelf_id in list(fan_status.keys()):
        if shelf_id not in fan_commands and fan_status[shelf_id]['fanOn']:
            shelf_name = fan_status[shelf_id]['shelfName']
            print("\n" + "="*60)
            print(f"  ✅ [{shelf_name}] 湿度已达标，排风扇自动关闭")
            print("="*60 + "\n")
            logger.info(f"[{shelf_name}] FAN STOPPED - 排风扇已关闭")
            fan_status[shelf_id]['fanOn'] = False


def send_data(sensors):
    data = []
    for shelf_name, sensor in sensors:
        humidity = sensor.read()

        if fan_status.get(sensor.shelf_id, {}).get('fanOn', False):
            humidity = max(30.0, humidity - random.uniform(2, 5))
            humidity = round(humidity, 2)

        data.append({
            'shelfName': shelf_name,
            'shelfId': sensor.shelf_id,
            'level': sensor.level,
            'humidity': humidity,
            'timestamp': int(time.time() * 1000)
        })

    try:
        response = requests.post(f'{BASE_URL}/api/humidity', json=data, timeout=5)
        if response.status_code == 200:
            try:
                resp_data = response.json()
                process_fan_commands(resp_data)
            except:
                pass
            logger.info(f"Sent {len(data)} readings successfully")
        else:
            logger.warning(f"Failed to send data: {response.status_code}")
    except Exception as e:
        logger.error(f"Error sending data: {e}")


def main():
    global random
    import random

    logger.info("JOSS Agent starting...")
    sensors = init_sensors()
    logger.info(f"Initialized {len(sensors)} humidity sensors")
    logger.info("排风扇控制系统已就绪，等待后端指令...")

    while True:
        send_data(sensors)
        time.sleep(SEND_INTERVAL)


if __name__ == '__main__':
    main()
