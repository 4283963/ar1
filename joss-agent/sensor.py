import random
import time


class HumiditySensor:
    def __init__(self, shelf_id, level):
        self.shelf_id = shelf_id
        self.level = level
        self.base_humidity = 55.0

    def read(self):
        fluctuation = random.uniform(-5, 5)
        humidity = self.base_humidity + fluctuation

        if random.random() < 0.05:
            humidity += random.uniform(15, 25)

        return round(min(max(humidity, 30), 90), 2)
